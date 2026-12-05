package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type TeacherNotice struct {
	ID           int       `json:"id"`
	ClassName    string    `json:"class_name"`
	Subject      string    `json:"subject"`
	Title        string    `json:"title"`
	Message      string    `json:"message"`
	PostedBy     int       `json:"posted_by"`
	PostedByName string    `json:"posted_by_name"`
	CreatedAt    time.Time `json:"created_at"`
}

// GET /api/notices
func (h *QnaHandler) ListNotices(w http.ResponseWriter, r *http.Request) {
	currentUser, role, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}

	subjectFilter := strings.TrimSpace(r.URL.Query().Get("subject"))
	classFilter := strings.TrimSpace(r.URL.Query().Get("class_name"))

	query := `
		SELECT
			n.id,
			COALESCE(n.class_name, ''),
			COALESCE(n.subject, ''),
			n.title,
			n.message,
			n.posted_by,
			COALESCE(u.full_name, ''),
			n.created_at
		FROM teacher_notices n
		LEFT JOIN users u ON u.reg_no = n.posted_by
	`

	var (
		rows  pgx.Rows
		conds []string
		args  []any
		idx   = 1
	)

	if role == "student" {
		conds = append(conds, "LOWER(COALESCE(n.class_name, '')) = LOWER($"+itoa(idx)+")")
		args = append(args, strings.TrimSpace(currentUser.ClassName))
		idx++

		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			conds = append(conds, "LOWER(COALESCE(n.subject, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, subjectFilter)
			idx++
		}
	} else if role == "teacher" {
		if classFilter != "" {
			conds = append(conds, "LOWER(COALESCE(n.class_name, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, classFilter)
			idx++
		}

		allowed := sortedSubjectList(currentUser.Subjects)
		if len(allowed) == 0 {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode([]TeacherNotice{})
			return
		}

		placeholders := make([]string, len(allowed))
		for i, a := range allowed {
			placeholders[i] = "LOWER($" + itoa(idx) + ")"
			args = append(args, a)
			idx++
		}
		conds = append(conds, "LOWER(COALESCE(n.subject, '')) IN ("+strings.Join(placeholders, ", ")+")")
	} else {
		if classFilter != "" {
			conds = append(conds, "LOWER(COALESCE(n.class_name, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, classFilter)
			idx++
		}
		if subjectFilter != "" && !strings.EqualFold(subjectFilter, "all") {
			conds = append(conds, "LOWER(COALESCE(n.subject, '')) = LOWER($"+itoa(idx)+")")
			args = append(args, subjectFilter)
			idx++
		}
	}

	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY n.created_at DESC"

	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "Failed to load notices", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	notices := make([]TeacherNotice, 0)
	for rows.Next() {
		var n TeacherNotice
		if err := rows.Scan(
			&n.ID, &n.ClassName, &n.Subject,
			&n.Title, &n.Message, &n.PostedBy, &n.PostedByName, &n.CreatedAt,
		); err != nil {
			http.Error(w, "Failed to scan notice", http.StatusInternalServerError)
			return
		}
		notices = append(notices, n)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(notices)
}

// POST /api/notices
func (h *QnaHandler) CreateNotice(w http.ResponseWriter, r *http.Request) {
	teacherUser, role, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}
	if role != "teacher" && role != "admin" {
		http.Error(w, "Forbidden: only teachers or admins can post notices", http.StatusForbidden)
		return
	}

	var n TeacherNotice
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	n.Title = strings.TrimSpace(n.Title)
	n.Message = strings.TrimSpace(n.Message)
	n.ClassName = strings.TrimSpace(n.ClassName)

	if n.Title == "" || n.Message == "" {
		http.Error(w, "Title and message are required", http.StatusBadRequest)
		return
	}
	if n.ClassName == "" {
		http.Error(w, "Target class is required", http.StatusBadRequest)
		return
	}

	if role == "teacher" {
		designated := firstTeacherSubject(teacherUser.Subjects)
		if designated == "" {
			http.Error(w, "No subject assigned to teacher", http.StatusForbidden)
			return
		}
		n.Subject = designated
	} else {
		n.Subject = strings.TrimSpace(n.Subject)
		if n.Subject == "" {
			http.Error(w, "Subject is required", http.StatusBadRequest)
			return
		}
	}

	err := h.db.QueryRow(context.Background(), `
		INSERT INTO teacher_notices (class_name, subject, title, message, posted_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`, n.ClassName, n.Subject, n.Title, n.Message, teacherUser.RegNo).Scan(&n.ID, &n.CreatedAt)
	if err != nil {
		http.Error(w, "Failed to create notice", http.StatusInternalServerError)
		return
	}
	n.PostedBy = teacherUser.RegNo
	n.PostedByName = teacherUser.FullName

	if h.notif != nil {
		_ = h.notif.NotifyClassStudents(
			r.Context(),
			n.ClassName,
			"notice",
			n.ClassName+" • "+n.Subject+": "+n.Title,
			n.Message,
		)
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(n)
}