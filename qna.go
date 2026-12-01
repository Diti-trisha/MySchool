package main

import (
	"context"
	"encoding/json"
	"net/http"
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
	ID           int        `json:"id"`
	StudentRegNo int        `json:"student_reg_no"`
	StudentName  string     `json:"student_name"`
	Subject      string     `json:"subject"`
	Question     string     `json:"question"`
	Answer       string     `json:"answer"`
	AnsweredBy   *int       `json:"answered_by"`
	CreatedAt    time.Time  `json:"created_at"`
	AnsweredAt   *time.Time `json:"answered_at"`
}

type TeacherNotice struct {
	ID        int       `json:"id"`
	Dept      string    `json:"dept"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	PostedBy  int       `json:"posted_by"`
	CreatedAt time.Time `json:"created_at"`
}

// fetch current user profile from token reg_no
func (h *QnaHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	regNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	user, err := h.userRepo.GetUserByRegNo(r.Context(), regNo)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// strip password hash before returning profile
	user.Password = ""
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

// list all users for admin role management
func (h *QnaHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	role, _ := r.Context().Value("role").(string)
	if role != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT reg_no, full_name, email, dept, COALESCE(phone_no, ''), role
		FROM users
		ORDER BY reg_no ASC
	`)
	if err != nil {
		http.Error(w, "Failed to load users", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.RegNo, &u.FullName, &u.Email, &u.Dept, &u.PhoneNo, &u.Role); err != nil {
			http.Error(w, "Failed to scan user", http.StatusInternalServerError)
			return
		}
		users = append(users, u)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

// update a user's role as admin
func (h *QnaHandler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	role, _ := r.Context().Value("role").(string)
	if role != "admin" {
		http.Error(w, "Forbidden: admin access required", http.StatusForbidden)
		return
	}

	var req struct {
		RegNo int    `json:"reg_no"`
		Role  string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Role != "student" && req.Role != "teacher" && req.Role != "admin" {
		http.Error(w, "Invalid role", http.StatusBadRequest)
		return
	}

	_, err := h.db.Exec(context.Background(), `
		UPDATE users SET role = $1 WHERE reg_no = $2
	`, req.Role, req.RegNo)
	if err != nil {
		http.Error(w, "Failed to update role", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "updated"})
}

// return own questions for students or all questions for teachers/admins
func (h *QnaHandler) ListQuestions(w http.ResponseWriter, r *http.Request) {
	regNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	role, _ := r.Context().Value("role").(string)

	baseQuery := `
		SELECT q.id, q.student_reg_no, u.full_name, q.subject, q.question, q.answer, q.answered_by, q.created_at, q.answered_at
		FROM qna_questions q
		JOIN users u ON u.reg_no = q.student_reg_no
	`

	var (
		rows pgx.Rows
		err  error
	)

	if role == "teacher" || role == "admin" {
		rows, err = h.db.Query(r.Context(), baseQuery+` ORDER BY q.created_at DESC`)
	} else {
		rows, err = h.db.Query(r.Context(), baseQuery+` WHERE q.student_reg_no = $1 ORDER BY q.created_at DESC`, regNo)
	}
	if err != nil {
		http.Error(w, "Failed to load questions", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var items []QnAItem
	for rows.Next() {
		var item QnAItem
		if err := rows.Scan(
			&item.ID, &item.StudentRegNo, &item.StudentName, &item.Subject,
			&item.Question, &item.Answer, &item.AnsweredBy, &item.CreatedAt, &item.AnsweredAt,
		); err != nil {
			http.Error(w, "Failed to scan question", http.StatusInternalServerError)
			return
		}
		items = append(items, item)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

// create a new student question
func (h *QnaHandler) AskQuestion(w http.ResponseWriter, r *http.Request) {
	regNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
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
	if req.Subject == "" || req.Question == "" {
		http.Error(w, "Subject and question are required", http.StatusBadRequest)
		return
	}

	var id int
	var createdAt time.Time
	err := h.db.QueryRow(context.Background(), `
		INSERT INTO qna_questions (student_reg_no, subject, question)
		VALUES ($1, $2, $3)
		RETURNING id, created_at
	`, regNo, req.Subject, req.Question).Scan(&id, &createdAt)
	if err != nil {
		http.Error(w, "Failed to submit question", http.StatusInternalServerError)
		return
	}

	if h.notif != nil {
		_ = h.notif.NotifyAllTeachers(r.Context(), "qna_question", "New Question: "+req.Subject, req.Question)
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":         id,
		"created_at": createdAt,
	})
}

// save teacher or admin reply to a student question
func (h *QnaHandler) AnswerQuestion(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value("role").(string)
	if role != "teacher" && role != "admin" {
		http.Error(w, "Forbidden: only teachers or admins can answer questions", http.StatusForbidden)
		return
	}

	teacherRegNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		ID     int    `json:"id"`
		Answer string `json:"answer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}
	if req.ID == 0 || req.Answer == "" {
		http.Error(w, "Question ID and answer are required", http.StatusBadRequest)
		return
	}

	_, err := h.db.Exec(context.Background(), `
		UPDATE qna_questions
		SET answer = $1, answered_by = $2, answered_at = NOW()
		WHERE id = $3
	`, req.Answer, teacherRegNo, req.ID)
	if err != nil {
		http.Error(w, "Failed to save answer", http.StatusInternalServerError)
		return
	}

	var studentRegNo int64
	var subject string
	err = h.db.QueryRow(context.Background(), `
		UPDATE qna_questions
		SET answer = $1, answered_by = $2, answered_at = NOW()
		WHERE id = $3
		RETURNING student_reg_no, subject
	`, req.Answer, teacherRegNo, req.ID).Scan(&studentRegNo, &subject)
	if err != nil {
		http.Error(w, "Failed to save answer", http.StatusInternalServerError)
		return
	}

	if h.notif != nil {
		_ = h.notif.CreateForUser(r.Context(), studentRegNo, "qna_reply", "Q&A Reply: "+subject, req.Answer)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "answered"})
}

// list teacher notices for authenticated users
func (h *QnaHandler) ListNotices(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, dept, title, message, posted_by, created_at
		FROM teacher_notices
		ORDER BY created_at DESC
	`)
	if err != nil {
		http.Error(w, "Failed to load notices", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var notices []TeacherNotice
	for rows.Next() {
		var n TeacherNotice
		if err := rows.Scan(&n.ID, &n.Dept, &n.Title, &n.Message, &n.PostedBy, &n.CreatedAt); err != nil {
			http.Error(w, "Failed to scan notice", http.StatusInternalServerError)
			return
		}
		notices = append(notices, n)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(notices)
}

// post a new teacher notice (teachers and admins)
func (h *QnaHandler) CreateNotice(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value("role").(string)
	if role != "teacher" && role != "admin" {
		http.Error(w, "Forbidden: only teachers or admins can post notices", http.StatusForbidden)
		return
	}

	teacherRegNo, ok := r.Context().Value("reg_no").(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var n TeacherNotice
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}
	if n.Title == "" || n.Message == "" {
		http.Error(w, "Title and message are required", http.StatusBadRequest)
		return
	}
	if n.Dept == "" {
		n.Dept = "General"
	}

	err := h.db.QueryRow(context.Background(), `
		INSERT INTO teacher_notices (dept, title, message, posted_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`, n.Dept, n.Title, n.Message, teacherRegNo).Scan(&n.ID, &n.CreatedAt)
	if err != nil {
		http.Error(w, "Failed to create notice", http.StatusInternalServerError)
		return
	}
	n.PostedBy = teacherRegNo

	if h.notif != nil {
		_ = h.notif.NotifyAllStudents(r.Context(), "notice", "New Notice: "+n.Title, n.Dept+": "+n.Message)
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(n)
}
