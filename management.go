package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// GET /api/management
func (h *QnaHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireAdmin(w, r) {
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT
			reg_no,
			full_name,
			email,
			COALESCE(class_name, ''),
			COALESCE(subjects, ''),
			COALESCE(phone_no, ''),
			role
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
		if err := rows.Scan(
			&u.RegNo, &u.FullName, &u.Email,
			&u.ClassName, &u.Subjects, &u.PhoneNo, &u.Role,
		); err != nil {
			http.Error(w, "Failed to scan user", http.StatusInternalServerError)
			return
		}
		u.Subjects = normalizeSortedSubjects(u.Subjects)
		users = append(users, u)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

// PUT /api/management
func (h *QnaHandler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireAdmin(w, r) {
		return
	}

	var req struct {
		RegNo     int    `json:"reg_no"`
		Role      string `json:"role"`
		ClassName string `json:"class_name"`
		Subjects  string `json:"subjects"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.ClassName = strings.TrimSpace(req.ClassName)
	req.Subjects = normalizeSortedSubjects(req.Subjects)

	if req.Role != "student" && req.Role != "teacher" && req.Role != "admin" {
		http.Error(w, "Invalid role", http.StatusBadRequest)
		return
	}

	var classVal, subjVal string
	if req.Role == "student" {
		classVal = req.ClassName
	} else if req.Role == "teacher" {
		subjVal = req.Subjects
	}

	_, err := h.db.Exec(context.Background(), `
		UPDATE users
		SET
			role = $1,
			class_name = $2,
			subjects = $3
		WHERE reg_no = $4
	`, req.Role, classVal, subjVal, req.RegNo)
	if err != nil {
		http.Error(w, "Failed to update user", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "updated"})
}