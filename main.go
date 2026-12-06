package main

import (
	"context"
	"log"
	"net/http"
	"school-management/database"
	"time"
)

// stop caching for html files
func serveHTML(filename string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		http.ServeFile(w, r, filename)
	}
}

func main() {
	// handle connection to database
	if err := database.ConnectDB(); err != nil {
		log.Fatalf("Database connection error: %v", err)
	}
	defer database.CloseDB()

	// run intitial migration
	if err := database.RunMigration("./database/schema.sql"); err != nil {
		log.Fatalf("Migration error: %v", err)
	}

	db := database.DB

	// handlers
	userRepo := NewUserRepository(db)
	authHandler := NewAuthHandler(userRepo)
	calendarHandler := NewCalendarHandler(db)
	attendanceHandler := NewAttendanceHandler(db)
	routineHandler := NewRoutineHandler(db)
	notifService := NewNotificationService(db)
	qnaHandler := NewQnaHandler(db, userRepo, notifService)
	notepadHandler := NewNotepadHandler(db, notifService)

	// start reminder checker
	notifService.StartReminderSweeper(context.Background(), 30*time.Second)

	// handle css file
	http.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		http.ServeFile(w, r, "style.css")
	})

	// handle html files
	http.HandleFunc("/", serveHTML("./html/login.html"))
	http.HandleFunc("/login", serveHTML("./html/login.html"))
	http.HandleFunc("/register", serveHTML("./html/register.html"))
	http.HandleFunc("/home", serveHTML("./html/home.html"))
	http.HandleFunc("/calendar", serveHTML("./html/calendar.html"))
	http.HandleFunc("/attendance", serveHTML("./html/attendance.html"))
	http.HandleFunc("/routine", serveHTML("./html/routine.html"))
	http.HandleFunc("/profile", serveHTML("./html/profile.html"))
	http.HandleFunc("/management", serveHTML("./html/management.html"))
	http.HandleFunc("/notices", serveHTML("./html/notices.html"))
	http.HandleFunc("/qna", serveHTML("./html/qna.html"))
	http.HandleFunc("/notepad", serveHTML("./html/notepad.html"))
	http.HandleFunc("/notifications", serveHTML("./html/notifications.html"))

	// handle api endpoints
	http.HandleFunc("/api/register", authHandler.Register)
	http.HandleFunc("/api/login", authHandler.Login)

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

	http.HandleFunc("/api/profile", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			qnaHandler.GetProfile(w, r)
		case http.MethodPut:
			qnaHandler.UpdateProfile(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/api/subjects", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			qnaHandler.ListSubjects(w, r)
		case http.MethodPost:
			qnaHandler.CreateSubject(w, r)
		case http.MethodDelete:
			qnaHandler.DeleteSubject(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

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
