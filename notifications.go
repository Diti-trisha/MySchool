package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const maxNotificationsPerUser = 50

type Notification struct {
	ID           int64     `json:"id"`
	RecipientReg int64     `json:"recipient_reg_no"`
	Kind         string    `json:"kind"`
	Title        string    `json:"title"`
	Message      string    `json:"message"`
	CreatedAt    time.Time `json:"created_at"`
}

type NotificationService struct {
	db *pgxpool.Pool
}

func NewNotificationService(db *pgxpool.Pool) *NotificationService {
	return &NotificationService{db: db}
}

func trimNotifications(ctx context.Context, execer interface {
	Exec(context.Context, string, ...any) (any, error)
}, recipientRegNo int64) {
	// handled via helper below with *pgxpool.Pool or pgx.Tx
}

func (s *NotificationService) pruneUserNotifications(ctx context.Context, recipientRegNo int64) {
	const q = `
		DELETE FROM notifications
		WHERE recipient_reg_no = $1
		  AND id NOT IN (
			  SELECT id
			  FROM notifications
			  WHERE recipient_reg_no = $1
			  ORDER BY created_at DESC, id DESC
			  LIMIT $2
		  )
	`
	_, _ = s.db.Exec(ctx, q, recipientRegNo, maxNotificationsPerUser)
}

func (s *NotificationService) CreateForUser(ctx context.Context, recipientRegNo int64, kind, title, message string) error {
	if recipientRegNo <= 0 {
		return nil
	}
	const q = `
		INSERT INTO notifications (recipient_reg_no, kind, title, message, created_at)
		VALUES ($1, $2, $3, $4, NOW())
	`
	if _, err := s.db.Exec(ctx, q, recipientRegNo, kind, title, message); err != nil {
		return err
	}
	s.pruneUserNotifications(ctx, recipientRegNo)
	return nil
}

func (s *NotificationService) NotifyAllStudents(ctx context.Context, kind, title, message string) error {
	rows, err := s.db.Query(ctx, `SELECT reg_no FROM users WHERE LOWER(role) = 'student'`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var studentRegs []int64
	for rows.Next() {
		var reg int64
		if err := rows.Scan(&reg); err != nil {
			return err
		}
		studentRegs = append(studentRegs, reg)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, reg := range studentRegs {
		_ = s.CreateForUser(ctx, reg, kind, title, message)
	}
	return nil
}

func (s *NotificationService) NotifyAllTeachers(ctx context.Context, kind, title, message string) error {
	rows, err := s.db.Query(ctx, `SELECT reg_no FROM users WHERE LOWER(role) = 'teacher'`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var teacherRegs []int64
	for rows.Next() {
		var reg int64
		if err := rows.Scan(&reg); err != nil {
			return err
		}
		teacherRegs = append(teacherRegs, reg)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, reg := range teacherRegs {
		_ = s.CreateForUser(ctx, reg, kind, title, message)
	}
	return nil
}

// ProcessDueReminders finds reminders whose duration/time has ended, notifies the
// owning teacher, and deletes the reminder so it no longer remains in reminders.
func (s *NotificationService) ProcessDueReminders(ctx context.Context, filterTeacherRegNo int64) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	type dueItem struct {
		ID           int64
		TeacherRegNo int64
		Title        string
		RemindAt     time.Time
	}

	var due []dueItem
	if filterTeacherRegNo > 0 {
		rows, err := tx.Query(ctx, `
			SELECT id, teacher_reg_no, title, remind_at
			FROM teacher_reminders
			WHERE teacher_reg_no = $1 AND remind_at <= NOW()
			ORDER BY remind_at ASC, id ASC
			FOR UPDATE
		`, filterTeacherRegNo)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d dueItem
			if err := rows.Scan(&d.ID, &d.TeacherRegNo, &d.Title, &d.RemindAt); err != nil {
				rows.Close()
				return err
			}
			due = append(due, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	} else {
		rows, err := tx.Query(ctx, `
			SELECT id, teacher_reg_no, title, remind_at
			FROM teacher_reminders
			WHERE remind_at <= NOW()
			ORDER BY remind_at ASC, id ASC
			FOR UPDATE
		`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d dueItem
			if err := rows.Scan(&d.ID, &d.TeacherRegNo, &d.Title, &d.RemindAt); err != nil {
				rows.Close()
				return err
			}
			due = append(due, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	for _, d := range due {
		msg := d.Title
		if _, err := tx.Exec(ctx, `
			INSERT INTO notifications (recipient_reg_no, kind, title, message, created_at)
			VALUES ($1, 'reminder', 'Reminder Ended', $2, NOW())
		`, d.TeacherRegNo, msg); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			DELETE FROM teacher_reminders
			WHERE id = $1 AND teacher_reg_no = $2
		`, d.ID, d.TeacherRegNo); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	for _, d := range due {
		s.pruneUserNotifications(ctx, d.TeacherRegNo)
	}
	return nil
}

func (s *NotificationService) StartReminderSweeper(ctx context.Context, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.ProcessDueReminders(ctx, 0)
			}
		}
	}()
}

func extractUserRegNo(r *http.Request) int64 {
	switch v := r.Context().Value("reg_no").(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// GET /api/notifications
func (s *NotificationService) List(w http.ResponseWriter, r *http.Request) {
	regNo := extractUserRegNo(r)
	if regNo <= 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	role, _ := r.Context().Value("role").(string)
	if strings.ToLower(role) == "teacher" {
		_ = s.ProcessDueReminders(r.Context(), regNo)
	}

	s.pruneUserNotifications(r.Context(), regNo)

	const q = `
		SELECT id, recipient_reg_no, kind, title, message, created_at
		FROM notifications
		WHERE recipient_reg_no = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2
	`
	rows, err := s.db.Query(r.Context(), q, regNo, maxNotificationsPerUser)
	if err != nil {
		http.Error(w, "Failed to load notifications", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	list := make([]Notification, 0)
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.RecipientReg, &n.Kind, &n.Title, &n.Message, &n.CreatedAt); err != nil {
			http.Error(w, "Failed to read notification", http.StatusInternalServerError)
			return
		}
		list = append(list, n)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

// DELETE /api/notifications?id=1 (optional single delete)
func (s *NotificationService) Delete(w http.ResponseWriter, r *http.Request) {
	regNo := extractUserRegNo(r)
	if regNo <= 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "Invalid id", http.StatusBadRequest)
		return
	}

	cmd, err := s.db.Exec(r.Context(), `DELETE FROM notifications WHERE id = $1 AND recipient_reg_no = $2`, id, regNo)
	if err != nil {
		http.Error(w, "Failed to delete notification", http.StatusInternalServerError)
		return
	}
	if cmd.RowsAffected() == 0 {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}