package main

import (
	"context"
	"log"
	"net/http"
	"time"
)

// disable browser caching for html files
func serveHTML(filename string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		http.ServeFile(w, r, filename)
	}
}

func main() {
	// connect to database
	if err := ConnectDB(); err != nil {
		log.Fatalf("Database connection error: %v", err)
	}
	defer CloseDB()

	// run initial schema
	if err := RunMigration("schema.sql"); err != nil {
		log.Fatalf("Migration error: %v", err)
	}

	// initialize repos and handlers
	userRepo := NewUserRepository(DB)
	authHandler := NewAuthHandler(userRepo)
	calendarHandler := NewCalendarHandler(DB)
	attendanceHandler := NewAttendanceHandler(DB)
	routineHandler := NewRoutineHandler(DB)
	notifService := NewNotificationService(DB)
	qnaHandler := NewQnaHandler(DB, userRepo, notifService)
	notepadHandler := NewNotepadHandler(DB, notifService)

	notifService.StartReminderSweeper(context.Background(), 30*time.Second)

	// serve css
	http.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		http.ServeFile(w, r, "style.css")
	})

	// auth pages
	http.HandleFunc("/login", serveHTML("login.html"))
	http.HandleFunc("/register", serveHTML("register.html"))

	// feature pages
	http.HandleFunc("/home", serveHTML("home.html"))
	http.HandleFunc("/calendar", serveHTML("calendar.html"))
	http.HandleFunc("/attendance", serveHTML("attendance.html"))
	http.HandleFunc("/routine", serveHTML("routine.html"))
	http.HandleFunc("/profile", serveHTML("profile.html"))
	http.HandleFunc("/management", serveHTML("management.html"))
	http.HandleFunc("/notices", serveHTML("notices.html"))
	http.HandleFunc("/qna", serveHTML("qna.html"))
	http.HandleFunc("/notepad", serveHTML("notepad.html"))
	http.HandleFunc("/notifications", serveHTML("notifications.html"))

	// auth endpoints
	http.HandleFunc("/api/register", authHandler.Register)
	http.HandleFunc("/api/login", authHandler.Login)

	// feature api endpoints
	http.HandleFunc("/api/calendar", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			calendarHandler.GetMonth(w, r)
		case http.MethodPut:
			calendarHandler.SetDay(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/attendance", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			attendanceHandler.GetSheet(w, r)
		case http.MethodPut:
			attendanceHandler.SetTick(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/routine", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			routineHandler.GetRoutine(w, r)
		case http.MethodPost:
			routineHandler.CreateSlot(w, r)
		case http.MethodPut:
			routineHandler.UpdateSlot(w, r)
		case http.MethodDelete:
			routineHandler.DeleteSlot(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/profile", JWTMiddleware(qnaHandler.GetProfile))

	http.HandleFunc("/api/management", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			qnaHandler.GetUsers(w, r)
		case http.MethodPut:
			qnaHandler.UpdateUserRole(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/notices", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			qnaHandler.ListNotices(w, r)
		case http.MethodPost:
			qnaHandler.CreateNotice(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/qna", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			qnaHandler.ListQuestions(w, r)
		case http.MethodPost:
			qnaHandler.AskQuestion(w, r)
		case http.MethodPut:
			qnaHandler.AnswerQuestion(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/notepad/notes", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			notepadHandler.ListNotes(w, r)
		case http.MethodPost:
			notepadHandler.CreateNote(w, r)
		case http.MethodPut:
			notepadHandler.UpdateNote(w, r)
		case http.MethodDelete:
			notepadHandler.DeleteNote(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/notepad/reminders", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			notepadHandler.ListReminders(w, r)
		case http.MethodPost:
			notepadHandler.CreateReminder(w, r)
		case http.MethodPut:
			notepadHandler.ToggleReminder(w, r)
		case http.MethodDelete:
			notepadHandler.DeleteReminder(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/notifications", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			notifService.List(w, r)
		case http.MethodDelete:
			notifService.Delete(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	log.Println("Server running on http://localhost:8080...")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
