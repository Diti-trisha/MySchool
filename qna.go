package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type QnaHandler struct {
	db       *pgxpool.Pool
	userRepo *UserRepository
	notif    *NotificationService
}

func NewQnaHandler(db *pgxpool.Pool, userRepo *UserRepository, notif *NotificationService) *QnaHandler {
	return &QnaHandler{
		db:       db,
		userRepo: userRepo,
		notif:    notif,
	}
}

type QnAItem struct {
	ID             int        `json:"id"`
	StudentRegNo   int        `json:"student_reg_no"`
	StudentName    string     `json:"student_name"`
	ClassName      string     `json:"class_name"`
	Subject        string     `json:"subject"`
	Question       string     `json:"question"`
	Answer         string     `json:"answer"`
	AnsweredBy     *int       `json:"answered_by"`
	AnsweredByName string     `json:"answered_by_name"`
	CreatedAt      time.Time  `json:"created_at"`
	AnsweredAt     *time.Time `json:"answered_at"`
}

func sortedSubjectList(raw string) []string {
	seen := make(map[string]struct{})
	var list []string
	for _, p := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			list = append(list, trimmed)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		li, lj := strings.ToLower(list[i]), strings.ToLower(list[j])
		if li == lj {
			return list[i] < list[j]
		}
		return li < lj
	})
	return list
}

func normalizeSortedSubjects(raw string) string {
	return strings.Join(sortedSubjectList(raw), ", ")
}

func teacherHasSubject(teacherSubjectsRaw, subject string) bool {
	target := strings.ToLower(strings.TrimSpace(subject))
	if target == "" {
		return false
	}
	for _, s := range sortedSubjectList(teacherSubjectsRaw) {
		if strings.ToLower(s) == target {
			return true
		}
	}
	return false
}

func firstTeacherSubject(teacherSubjectsRaw string) string {
	list := sortedSubjectList(teacherSubjectsRaw)
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	role, _ := r.Context().Value("role").(string)
	if !strings.EqualFold(role, "admin") {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return false
	}
	return true
}

func (h *QnaHandler) currentUserFromContext(w http.ResponseWriter, r *http.Request) (*User, string, bool) {
	regNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return nil, "", false
	}
	role, _ := r.Context().Value("role").(string)
	user, err := h.userRepo.GetUserByRegNo(r.Context(), regNo)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return nil, "", false
	}
	return user, strings.ToLower(strings.TrimSpace(role)), true
}

// GET /api/qna
func (h *QnaHandler) ListQuestions(w http.ResponseWriter, r *http.Request) {
	currentUser, role, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}

	subjectFilter := strings.TrimSpace(r.URL.Query().Get("subject"))
	classFilter := strings.TrimSpace(r.URL.Query().Get("class_name"))

	baseQuery := `
		SELECT
			q.id,
			q.student_reg_no,
			u.full_name,
			COALESCE(NULLIF(q.class_name, ''), COALESCE(u.class_name, '')),
			COALESCE(q.subject, ''),
			q.question,
			q.answer,
			q.answered_by,
			COALESCE(ans.full_name, ''),
			q.created_at,
			q.answered_at
		FROM qna_questions q
		JOIN users u ON u.reg_no = q.student_reg_no
		LEFT JOIN users ans ON ans.reg_no = q.answered_by
	`

	var (
		rows  pgx.Rows
		conds []string
		args  []any
		idx   = 1
	)

	if role == "student" {
		conds = append(conds, "LOWER(COALESCE(NULLIF(q.class_name, ''), COALESCE(u.class_name, ''))) = LOWER($"+itoa(idx)+")")
		args = append(args, strings.TrimSpace(currentUser.ClassName))
		idx++

		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			conds = append(conds, "LOWER(COALESCE(q.subject, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, subjectFilter)
			idx++
		}
	} else if role == "teacher" {
		if classFilter != "" {
			conds = append(conds, "LOWER(COALESCE(NULLIF(q.class_name, ''), COALESCE(u.class_name, ''))) = LOWER($"+itoa(idx)+")")
			args = append(args, classFilter)
			idx++
		}

		allowed := sortedSubjectList(currentUser.Subjects)
		if len(allowed) == 0 {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode([]QnAItem{})
			return
		}

		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			if !teacherHasSubject(currentUser.Subjects, subjectFilter) {
				http.Error(w, "Forbidden: subject not assigned to teacher", http.StatusForbidden)
				return
			}
			conds = append(conds, "LOWER(COALESCE(q.subject, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, subjectFilter)
			idx++
		} else {
			placeholders := make([]string, len(allowed))
			for i, a := range allowed {
				placeholders[i] = "LOWER($" + itoa(idx) + ")"
				args = append(args, a)
				idx++
			}
			conds = append(conds, "LOWER(COALESCE(q.subject, '')) IN ("+strings.Join(placeholders, ", ")+")")
		}
	} else {
		if classFilter != "" {
			conds = append(conds, "LOWER(COALESCE(NULLIF(q.class_name, ''), COALESCE(u.class_name, ''))) = LOWER($"+itoa(idx)+")")
			args = append(args, classFilter)
			idx++
		}
		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			conds = append(conds, "LOWER(COALESCE(q.subject, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, subjectFilter)
			idx++
		}
	}

	query := baseQuery
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY q.created_at DESC"

	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "Failed to load questions", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	items := make([]QnAItem, 0)
	for rows.Next() {
		var item QnAItem
		if err := rows.Scan(
			&item.ID, &item.StudentRegNo, &item.StudentName, &item.ClassName,
			&item.Subject, &item.Question, &item.Answer, &item.AnsweredBy,
			&item.AnsweredByName, &item.CreatedAt, &item.AnsweredAt,
		); err != nil {
			http.Error(w, "Failed to scan question", http.StatusInternalServerError)
			return
		}
		items = append(items, item)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

// POST /api/qna
func (h *QnaHandler) AskQuestion(w http.ResponseWriter, r *http.Request) {
	currentUser, _, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}

	var req struct {
		Subject  string `json:"subject"`
		Question string `json:"question"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	req.Subject = strings.TrimSpace(req.Subject)
	req.Question = strings.TrimSpace(req.Question)
	if req.Subject == "" || req.Question == "" {
		http.Error(w, "Subject and question are required", http.StatusBadRequest)
		return
	}

	studentClass := strings.TrimSpace(currentUser.ClassName)

	var id int
	var createdAt time.Time
	err := h.db.QueryRow(context.Background(), `
		INSERT INTO qna_questions (student_reg_no, class_name, subject, question)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`, currentUser.RegNo, studentClass, req.Subject, req.Question).Scan(&id, &createdAt)
	if err != nil {
		http.Error(w, "Failed to submit question", http.StatusInternalServerError)
		return
	}

	if h.notif != nil {
		_ = h.notif.NotifySubjectTeachers(
			r.Context(),
			req.Subject,
			"qna_question",
			"New Question ("+studentClass+" • "+req.Subject+")",
			req.Question,
		)
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":         id,
		"class_name": studentClass,
		"subject":    req.Subject,
		"created_at": createdAt,
	})
}

// PUT /api/qna
func (h *QnaHandler) AnswerQuestion(w http.ResponseWriter, r *http.Request) {
	teacherUser, role, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}
	if role != "teacher" && role != "admin" {
		http.Error(w, "Forbidden: only teachers or admins can answer questions", http.StatusForbidden)
		return
	}

	var req struct {
		ID        int    `json:"id"`
		Answer    string `json:"answer"`
		ClassName string `json:"class_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	req.Answer = strings.TrimSpace(req.Answer)
	req.ClassName = strings.TrimSpace(req.ClassName)
	if req.ID == 0 || req.Answer == "" {
		http.Error(w, "Question ID and answer are required", http.StatusBadRequest)
		return
	}

	var existingClass, existingSubject string
	err := h.db.QueryRow(r.Context(), `
		SELECT COALESCE(class_name, ''), COALESCE(subject, '')
		FROM qna_questions
		WHERE id = $1
	`, req.ID).Scan(&existingClass, &existingSubject)
	if err != nil {
		http.Error(w, "Question not found", http.StatusNotFound)
		return
	}

	if role == "teacher" {
		if !teacherHasSubject(teacherUser.Subjects, existingSubject) {
			http.Error(w, "Forbidden: you cannot answer questions outside your assigned subject", http.StatusForbidden)
			return
		}
		if req.ClassName != "" && !strings.EqualFold(req.ClassName, existingClass) {
			http.Error(w, "Forbidden: class does not match question class", http.StatusForbidden)
			return
		}
	}

	chosenSubject := existingSubject
	if chosenSubject == "" && role == "teacher" {
		chosenSubject = firstTeacherSubject(teacherUser.Subjects)
	}

	var studentRegNo int64
	var qClass, qSubject string
	err = h.db.QueryRow(context.Background(), `
		UPDATE qna_questions
		SET
			answer = $1,
			answered_by = $2,
			answered_at = NOW(),
			class_name = CASE WHEN $3 <> '' THEN $3 ELSE class_name END,
			subject = CASE WHEN $4 <> '' THEN $4 ELSE subject END
		WHERE id = $5
		RETURNING student_reg_no, COALESCE(class_name, ''), COALESCE(subject, '')
	`, req.Answer, teacherUser.RegNo, req.ClassName, chosenSubject, req.ID).Scan(&studentRegNo, &qClass, &qSubject)
	if err != nil {
		http.Error(w, "Failed to save answer", http.StatusInternalServerError)
		return
	}

	targetClass := qClass
	if req.ClassName != "" {
		targetClass = req.ClassName
	}

	if h.notif != nil {
		_ = h.notif.CreateForUser(
			r.Context(),
			studentRegNo,
			"qna_reply",
			"Q&A Reply ("+qSubject+")",
			req.Answer,
		)
		if targetClass != "" && qSubject != "" {
			_ = h.notif.NotifyClassStudents(
				r.Context(),
				targetClass,
				"qna_reply",
				targetClass+" • "+qSubject+" Update",
				req.Answer,
			)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "answered"})
}

func itoa(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = digits[i%10]
		i /= 10
	}
	return string(buf[pos:])
}