package main

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RoutineSlot struct {
	ID        int    `json:"id"`
	ClassName string `json:"class_name"`
	Subject   string `json:"subject"`
	SlotOrder int    `json:"slot_order"`
	SlotType  string `json:"slot_type"` // "class" | "break"
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Title     string `json:"title"`
	Teacher   string `json:"teacher"`
	Classroom string `json:"classroom"`
}

type RoutineHandler struct {
	db       *pgxpool.Pool
	userRepo *UserRepository
}

func NewRoutineHandler(db *pgxpool.Pool, userRepo ...*UserRepository) *RoutineHandler {
	var repo *UserRepository
	if len(userRepo) > 0 {
		repo = userRepo[0]
	}
	return &RoutineHandler{
		db:       db,
		userRepo: repo,
	}
}

func parseRoutineSubjects(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	var parts []string
	if strings.HasPrefix(trimmed, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			parts = arr
		}
	}
	if len(parts) == 0 {
		trimmed = strings.Trim(trimmed, "{}")
		parts = strings.Split(trimmed, ",")
	}

	seen := make(map[string]struct{})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(strings.Trim(p, `"`))
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			out = append(out, s)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i]), strings.ToLower(out[j])
		if li == lj {
			return out[i] < out[j]
		}
		return li < lj
	})
	return out
}

func (h *RoutineHandler) currentUser(w http.ResponseWriter, r *http.Request) (*User, string, bool) {
	role, _ := r.Context().Value("role").(string)
	roleLower := strings.ToLower(strings.TrimSpace(role))
	regNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return nil, "", false
	}
	if h.userRepo == nil {
		return &User{RegNo: regNo, Role: roleLower}, roleLower, true
	}
	u, err := h.userRepo.GetUserByRegNo(r.Context(), regNo)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return nil, "", false
	}
	return u, roleLower, true
}

func validateRoutineSlot(req *RoutineSlot) string {
	req.ClassName = strings.TrimSpace(req.ClassName)
	req.Subject = strings.TrimSpace(req.Subject)
	req.SlotType = strings.ToLower(strings.TrimSpace(req.SlotType))
	req.StartTime = strings.TrimSpace(req.StartTime)
	req.EndTime = strings.TrimSpace(req.EndTime)
	req.Title = strings.TrimSpace(req.Title)
	req.Teacher = strings.TrimSpace(req.Teacher)
	req.Classroom = strings.TrimSpace(req.Classroom)

	if req.ClassName == "" {
		req.ClassName = "Class 6"
	}
	if req.SlotType != "class" && req.SlotType != "break" {
		return "Slot type must be class or break"
	}
	if req.StartTime == "" || req.EndTime == "" || req.Title == "" {
		return "Start time, end time, and title are required"
	}
	if req.SlotOrder <= 0 {
		req.SlotOrder = 1
	}
	if req.SlotType == "break" {
		req.Teacher = ""
		req.Classroom = ""
	} else if req.Subject == "" {
		req.Subject = req.Title
	}
	return ""
}

// GET /api/routine
func (h *RoutineHandler) GetRoutine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, role, ok := h.currentUser(w, r)
	if !ok {
		return
	}

	classFilter := strings.TrimSpace(r.URL.Query().Get("class_name"))
	subjectFilter := strings.TrimSpace(r.URL.Query().Get("subject"))

	query := `
		SELECT id, COALESCE(class_name, ''), COALESCE(subject, ''), slot_order, slot_type, start_time, end_time, title, teacher, classroom
		FROM routine_slots
	`

	var (
		conds []string
		args  []any
		idx   = 1
	)

	if role == "student" {
		if strings.TrimSpace(user.ClassName) != "" {
			conds = append(conds, "LOWER(COALESCE(class_name, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, strings.TrimSpace(user.ClassName))
			idx++
		}
		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			conds = append(conds, "(slot_type = 'break' OR LOWER(COALESCE(NULLIF(subject, ''), title)) = LOWER($"+itoa(idx)+"))")
			args = append(args, subjectFilter)
			idx++
		}
	} else if role == "teacher" {
		if classFilter != "" {
			conds = append(conds, "LOWER(COALESCE(class_name, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, classFilter)
			idx++
		}
		allowed := parseRoutineSubjects(user.Subjects)
		if len(allowed) > 0 {
			placeholders := make([]string, len(allowed))
			for i, a := range allowed {
				placeholders[i] = "LOWER($" + itoa(idx) + ")"
				args = append(args, a)
				idx++
			}
			inClause := strings.Join(placeholders, ", ")
			conds = append(conds, "(slot_type = 'break' OR LOWER(COALESCE(NULLIF(subject, ''), title)) IN ("+inClause+"))")
		}
	} else {
		if classFilter != "" {
			conds = append(conds, "LOWER(COALESCE(class_name, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, classFilter)
			idx++
		}
		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			conds = append(conds, "(slot_type = 'break' OR LOWER(COALESCE(NULLIF(subject, ''), title)) = LOWER($"+itoa(idx)+"))")
			args = append(args, subjectFilter)
			idx++
		}
	}

	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY slot_order ASC, start_time ASC, id ASC"

	var rows pgx.Rows
	var err error
	if len(args) > 0 {
		rows, err = h.db.Query(r.Context(), query, args...)
	} else {
		rows, err = h.db.Query(r.Context(), query)
	}
	if err != nil {
		http.Error(w, "Failed to load routine", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	slots := make([]RoutineSlot, 0)
	for rows.Next() {
		var s RoutineSlot
		if err := rows.Scan(
			&s.ID, &s.ClassName, &s.Subject, &s.SlotOrder, &s.SlotType,
			&s.StartTime, &s.EndTime, &s.Title, &s.Teacher, &s.Classroom,
		); err != nil {
			http.Error(w, "Failed to read routine slot", http.StatusInternalServerError)
			return
		}
		slots = append(slots, s)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Routine rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"slots": slots,
	})
}

// POST /api/routine
func (h *RoutineHandler) CreateSlot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, role, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	if role != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	var req RoutineSlot
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}
	if msg := validateRoutineSlot(&req); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	err := h.db.QueryRow(r.Context(), `
		INSERT INTO routine_slots (class_name, subject, slot_order, slot_type, start_time, end_time, title, teacher, classroom)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, req.ClassName, req.Subject, req.SlotOrder, req.SlotType, req.StartTime, req.EndTime, req.Title, req.Teacher, req.Classroom).Scan(&req.ID)
	if err != nil {
		http.Error(w, "Failed to create routine slot", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(req)
}

// PUT /api/routine
func (h *RoutineHandler) UpdateSlot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, role, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	if role != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	var req RoutineSlot
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}
	if req.ID <= 0 {
		http.Error(w, "Valid slot ID is required", http.StatusBadRequest)
		return
	}
	if msg := validateRoutineSlot(&req); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	cmd, err := h.db.Exec(r.Context(), `
		UPDATE routine_slots
		SET class_name = $1,
		    subject = $2,
		    slot_order = $3,
		    slot_type = $4,
		    start_time = $5,
		    end_time = $6,
		    title = $7,
		    teacher = $8,
		    classroom = $9
		WHERE id = $10
	`, req.ClassName, req.Subject, req.SlotOrder, req.SlotType, req.StartTime, req.EndTime, req.Title, req.Teacher, req.Classroom, req.ID)
	if err != nil {
		http.Error(w, "Failed to update routine slot", http.StatusInternalServerError)
		return
	}
	if cmd.RowsAffected() == 0 {
		http.Error(w, "Routine slot not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(req)
}

// DELETE /api/routine?id=1
func (h *RoutineHandler) DeleteSlot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, role, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	if role != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	idStr := strings.TrimSpace(r.URL.Query().Get("id"))
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		http.Error(w, "Invalid slot ID", http.StatusBadRequest)
		return
	}

	cmd, err := h.db.Exec(r.Context(), `DELETE FROM routine_slots WHERE id = $1`, id)
	if err != nil {
		http.Error(w, "Failed to delete routine slot", http.StatusInternalServerError)
		return
	}
	if cmd.RowsAffected() == 0 {
		http.Error(w, "Routine slot not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}
