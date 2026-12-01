package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type TeacherNote struct {
	ID           int64     `json:"id"`
	TeacherRegNo int64     `json:"teacher_reg_no"`
	Title        string    `json:"title"`
	MaterialLink string    `json:"material_link"`
	Content      string    `json:"content"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SaveNoteRequest struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	MaterialLink string `json:"material_link"`
	Content      string `json:"content"`
}

type TeacherReminder struct {
	ID           int64     `json:"id"`
	TeacherRegNo int64     `json:"teacher_reg_no"`
	Title        string    `json:"title"`
	RemindAt     time.Time `json:"remind_at"`
	IsDone       bool      `json:"is_done"`
	CreatedAt    time.Time `json:"created_at"`
}

type CreateReminderRequest struct {
	Title    string `json:"title"`
	RemindAt string `json:"remind_at"` // RFC3339 or "YYYY-MM-DDTHH:MM" in UTC+6
}

type ToggleReminderRequest struct {
	ID     int64 `json:"id"`
	IsDone bool  `json:"is_done"`
}

type NotepadHandler struct {
	db    *pgxpool.Pool
	notif *NotificationService
}

func NewNotepadHandler(db *pgxpool.Pool, notif *NotificationService) *NotepadHandler {
	return &NotepadHandler{
		db:    db,
		notif: notif,
	}
}

func requireTeacher(w http.ResponseWriter, r *http.Request) (int64, bool) {
	role, _ := r.Context().Value("role").(string)
	if strings.ToLower(role) != "teacher" {
		http.Error(w, "Forbidden: teacher access required", http.StatusForbidden)
		return 0, false
	}

	var regNo int64
	switch v := r.Context().Value("reg_no").(type) {
	case int64:
		regNo = v
	case int:
		regNo = int64(v)
	case float64:
		regNo = int64(v)
	}

	if regNo <= 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return 0, false
	}

	return regNo, true
}

func parseReminderTime(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t.UTC(), nil
	}
	loc := time.FixedZone("UTC+6", 6*3600)
	t, err := time.ParseInLocation("2006-01-02T15:04", trimmed, loc)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// GET /api/notepad/notes
func (h *NotepadHandler) ListNotes(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	const q = `
		SELECT id, teacher_reg_no, title, material_link, content, updated_at
		FROM teacher_notes
		WHERE teacher_reg_no = $1
		ORDER BY updated_at DESC, id DESC
	`
	rows, err := h.db.Query(r.Context(), q, teacherRegNo)
	if err != nil {
		http.Error(w, "Failed to load notes", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	notes := make([]TeacherNote, 0)
	for rows.Next() {
		var n TeacherNote
		if err := rows.Scan(&n.ID, &n.TeacherRegNo, &n.Title, &n.MaterialLink, &n.Content, &n.UpdatedAt); err != nil {
			http.Error(w, "Failed to scan note", http.StatusInternalServerError)
			return
		}
		notes = append(notes, n)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(notes)
}

// POST /api/notepad/notes
func (h *NotepadHandler) CreateNote(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	var req SaveNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	req.MaterialLink = strings.TrimSpace(req.MaterialLink)
	req.Content = strings.TrimSpace(req.Content)
	if req.Title == "" || req.Content == "" {
		http.Error(w, "Title and content are required", http.StatusBadRequest)
		return
	}

	const q = `
		INSERT INTO teacher_notes (teacher_reg_no, title, material_link, content, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		RETURNING id, teacher_reg_no, title, material_link, content, updated_at
	`
	var note TeacherNote
	if err := h.db.QueryRow(r.Context(), q, teacherRegNo, req.Title, req.MaterialLink, req.Content).
		Scan(&note.ID, &note.TeacherRegNo, &note.Title, &note.MaterialLink, &note.Content, &note.UpdatedAt); err != nil {
		http.Error(w, "Failed to save note", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(note)
}

// PUT /api/notepad/notes
func (h *NotepadHandler) UpdateNote(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	var req SaveNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	req.MaterialLink = strings.TrimSpace(req.MaterialLink)
	req.Content = strings.TrimSpace(req.Content)
	if req.ID <= 0 || req.Title == "" || req.Content == "" {
		http.Error(w, "Valid id, title, and content are required", http.StatusBadRequest)
		return
	}

	const q = `
		UPDATE teacher_notes
		SET title = $1, material_link = $2, content = $3, updated_at = NOW()
		WHERE id = $4 AND teacher_reg_no = $5
		RETURNING id, teacher_reg_no, title, material_link, content, updated_at
	`
	var note TeacherNote
	err := h.db.QueryRow(r.Context(), q, req.Title, req.MaterialLink, req.Content, req.ID, teacherRegNo).
		Scan(&note.ID, &note.TeacherRegNo, &note.Title, &note.MaterialLink, &note.Content, &note.UpdatedAt)
	if err != nil {
		http.Error(w, "Note not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(note)
}

// DELETE /api/notepad/notes?id=123
func (h *NotepadHandler) DeleteNote(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "Invalid note id", http.StatusBadRequest)
		return
	}

	const q = `DELETE FROM teacher_notes WHERE id = $1 AND teacher_reg_no = $2`
	cmd, err := h.db.Exec(r.Context(), q, id, teacherRegNo)
	if err != nil {
		http.Error(w, "Failed to delete note", http.StatusInternalServerError)
		return
	}
	if cmd.RowsAffected() == 0 {
		http.Error(w, "Note not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GET /api/notepad/reminders
func (h *NotepadHandler) ListReminders(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	if h.notif != nil {
		_ = h.notif.ProcessDueReminders(r.Context(), teacherRegNo)
	}

	const q = `
		SELECT id, teacher_reg_no, title, remind_at, is_done, created_at
		FROM teacher_reminders
		WHERE teacher_reg_no = $1
		ORDER BY is_done ASC, remind_at ASC, id ASC
	`
	rows, err := h.db.Query(r.Context(), q, teacherRegNo)
	if err != nil {
		http.Error(w, "Failed to load reminders", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	reminders := make([]TeacherReminder, 0)
	for rows.Next() {
		var rem TeacherReminder
		if err := rows.Scan(&rem.ID, &rem.TeacherRegNo, &rem.Title, &rem.RemindAt, &rem.IsDone, &rem.CreatedAt); err != nil {
			http.Error(w, "Failed to scan reminder", http.StatusInternalServerError)
			return
		}
		reminders = append(reminders, rem)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(reminders)
}

// POST /api/notepad/reminders
func (h *NotepadHandler) CreateReminder(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	var req CreateReminderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		http.Error(w, "Reminder title is required", http.StatusBadRequest)
		return
	}

	remindAt, err := parseReminderTime(req.RemindAt)
	if err != nil {
		http.Error(w, "Invalid reminder date/time", http.StatusBadRequest)
		return
	}

	const q = `
		INSERT INTO teacher_reminders (teacher_reg_no, title, remind_at)
		VALUES ($1, $2, $3)
		RETURNING id, teacher_reg_no, title, remind_at, is_done, created_at
	`
	var rem TeacherReminder
	if err := h.db.QueryRow(r.Context(), q, teacherRegNo, req.Title, remindAt).
		Scan(&rem.ID, &rem.TeacherRegNo, &rem.Title, &rem.RemindAt, &rem.IsDone, &rem.CreatedAt); err != nil {
		http.Error(w, "Failed to create reminder", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(rem)
}

// PUT /api/notepad/reminders
func (h *NotepadHandler) ToggleReminder(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	var req ToggleReminderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.ID <= 0 {
		http.Error(w, "Invalid reminder id", http.StatusBadRequest)
		return
	}

	const q = `
		UPDATE teacher_reminders
		SET is_done = $1
		WHERE id = $2 AND teacher_reg_no = $3
		RETURNING id, teacher_reg_no, title, remind_at, is_done, created_at
	`
	var rem TeacherReminder
	if err := h.db.QueryRow(r.Context(), q, req.IsDone, req.ID, teacherRegNo).
		Scan(&rem.ID, &rem.TeacherRegNo, &rem.Title, &rem.RemindAt, &rem.IsDone, &rem.CreatedAt); err != nil {
		http.Error(w, "Reminder not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rem)
}

// DELETE /api/notepad/reminders?id=123
func (h *NotepadHandler) DeleteReminder(w http.ResponseWriter, r *http.Request) {
	teacherRegNo, ok := requireTeacher(w, r)
	if !ok {
		return
	}

	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "Invalid reminder id", http.StatusBadRequest)
		return
	}

	const q = `DELETE FROM teacher_reminders WHERE id = $1 AND teacher_reg_no = $2`
	cmd, err := h.db.Exec(r.Context(), q, id, teacherRegNo)
	if err != nil {
		http.Error(w, "Failed to delete reminder", http.StatusInternalServerError)
		return
	}
	if cmd.RowsAffected() == 0 {
		http.Error(w, "Reminder not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}