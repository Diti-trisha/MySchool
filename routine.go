package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RoutineSlot struct {
	ID        int    `json:"id"`
	SlotOrder int    `json:"slot_order"`
	SlotType  string `json:"slot_type"` // "class" | "break"
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Title     string `json:"title"`
	Teacher   string `json:"teacher"`
	Classroom string `json:"classroom"`
}

type RoutineHandler struct {
	db *pgxpool.Pool
}

func NewRoutineHandler(db *pgxpool.Pool) *RoutineHandler {
	return &RoutineHandler{db: db}
}

// get /api/routine
func (h *RoutineHandler) GetRoutine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT id, slot_order, slot_type, start_time, end_time, title, teacher, classroom
		FROM routine_slots
		ORDER BY slot_order ASC, start_time ASC, id ASC
	`)
	if err != nil {
		http.Error(w, "Failed to load routine", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	slots := make([]RoutineSlot, 0)
	for rows.Next() {
		var s RoutineSlot
		if err := rows.Scan(
			&s.ID, &s.SlotOrder, &s.SlotType, &s.StartTime,
			&s.EndTime, &s.Title, &s.Teacher, &s.Classroom,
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

// post /api/routine
func (h *RoutineHandler) CreateSlot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	role, _ := r.Context().Value("role").(string)
	if strings.ToLower(role) != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	var req RoutineSlot
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	req.SlotType = strings.ToLower(strings.TrimSpace(req.SlotType))
	req.StartTime = strings.TrimSpace(req.StartTime)
	req.EndTime = strings.TrimSpace(req.EndTime)
	req.Title = strings.TrimSpace(req.Title)
	req.Teacher = strings.TrimSpace(req.Teacher)
	req.Classroom = strings.TrimSpace(req.Classroom)

	if req.SlotType != "class" && req.SlotType != "break" {
		http.Error(w, "Slot type must be class or break", http.StatusBadRequest)
		return
	}
	if req.StartTime == "" || req.EndTime == "" || req.Title == "" {
		http.Error(w, "Start time, end time, and title are required", http.StatusBadRequest)
		return
	}
	if req.SlotOrder <= 0 {
		req.SlotOrder = 1
	}
	if req.SlotType == "break" {
		req.Teacher = ""
		req.Classroom = ""
	}

	err := h.db.QueryRow(r.Context(), `
		INSERT INTO routine_slots (slot_order, slot_type, start_time, end_time, title, teacher, classroom)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, req.SlotOrder, req.SlotType, req.StartTime, req.EndTime, req.Title, req.Teacher, req.Classroom).Scan(&req.ID)
	if err != nil {
		http.Error(w, "Failed to create routine slot", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(req)
}

// put /api/routine
func (h *RoutineHandler) UpdateSlot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	role, _ := r.Context().Value("role").(string)
	if strings.ToLower(role) != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	var req RoutineSlot
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	req.SlotType = strings.ToLower(strings.TrimSpace(req.SlotType))
	req.StartTime = strings.TrimSpace(req.StartTime)
	req.EndTime = strings.TrimSpace(req.EndTime)
	req.Title = strings.TrimSpace(req.Title)
	req.Teacher = strings.TrimSpace(req.Teacher)
	req.Classroom = strings.TrimSpace(req.Classroom)

	if req.ID <= 0 {
		http.Error(w, "Valid slot ID is required", http.StatusBadRequest)
		return
	}
	if req.SlotType != "class" && req.SlotType != "break" {
		http.Error(w, "Slot type must be class or break", http.StatusBadRequest)
		return
	}
	if req.StartTime == "" || req.EndTime == "" || req.Title == "" {
		http.Error(w, "Start time, end time, and title are required", http.StatusBadRequest)
		return
	}
	if req.SlotOrder <= 0 {
		req.SlotOrder = 1
	}
	if req.SlotType == "break" {
		req.Teacher = ""
		req.Classroom = ""
	}

	cmd, err := h.db.Exec(r.Context(), `
		UPDATE routine_slots
		SET slot_order = $1,
		    slot_type = $2,
		    start_time = $3,
		    end_time = $4,
		    title = $5,
		    teacher = $6,
		    classroom = $7
		WHERE id = $8
	`, req.SlotOrder, req.SlotType, req.StartTime, req.EndTime, req.Title, req.Teacher, req.Classroom, req.ID)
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

// delete /api/routine?id=1
func (h *RoutineHandler) DeleteSlot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	role, _ := r.Context().Value("role").(string)
	if strings.ToLower(role) != "admin" {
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