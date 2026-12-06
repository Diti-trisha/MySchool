package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

type SubjectItem struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// GET /api/subjects
func (h *QnaHandler) ListSubjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT id, name
		FROM subjects_catalog
		ORDER BY LOWER(name) ASC, name ASC
	`)
	if err != nil {
		http.Error(w, "Failed to load subjects", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	list := make([]SubjectItem, 0)
	for rows.Next() {
		var s SubjectItem
		if err := rows.Scan(&s.ID, &s.Name); err != nil {
			http.Error(w, "Failed to scan subject", http.StatusInternalServerError)
			return
		}
		list = append(list, s)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

// POST /api/subjects (admin only)
func (h *QnaHandler) CreateSubject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireAdmin(w, r) {
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "Subject name is required", http.StatusBadRequest)
		return
	}

	var item SubjectItem
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO subjects_catalog (name)
		VALUES ($1)
		ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING id, name
	`, req.Name).Scan(&item.ID, &item.Name)
	if err != nil {
		http.Error(w, "Failed to save subject", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

// DELETE /api/subjects?name=... (admin only)
func (h *QnaHandler) DeleteSubject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireAdmin(w, r) {
		return
	}

	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		http.Error(w, "Subject name is required", http.StatusBadRequest)
		return
	}

	cmd, err := h.db.Exec(r.Context(), `
		DELETE FROM subjects_catalog
		WHERE LOWER(TRIM(name)) = LOWER($1)
	`, name)
	if err != nil {
		http.Error(w, "Failed to delete subject", http.StatusInternalServerError)
		return
	}
	if cmd.RowsAffected() == 0 {
		http.Error(w, "Subject not found", http.StatusNotFound)
		return
	}

	_, _ = h.db.Exec(r.Context(), `
		UPDATE users
		SET subjects = ''
		WHERE LOWER(TRIM(subjects)) = LOWER($1)
	`, name)

	w.WriteHeader(http.StatusNoContent)
}
