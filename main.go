package main

import (
	"log"
	"net/http"
)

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
	qnaHandler := NewQnaHandler(DB, userRepo)

	// frontend pages
	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "login.html")
	})
	http.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "register.html")
	})
	http.HandleFunc("/calendar", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "calendar.html")
	})
	http.HandleFunc("/attendance", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "attendance.html")
	})
	http.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "dashboard.html")
	})

	// auth and core feature endpoints
	http.HandleFunc("/api/register", authHandler.Register)
	http.HandleFunc("/api/login", authHandler.Login)
	http.HandleFunc("/api/calendar", JWTMiddleware(calendarHandler.GetMonth))
	http.HandleFunc("/api/calendar/day", JWTMiddleware(calendarHandler.SetDay))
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
	http.HandleFunc("/api/profile", JWTMiddleware(qnaHandler.GetProfile))
	http.HandleFunc("/api/admin/users", JWTMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			qnaHandler.GetUsers(w, r)
		case http.MethodPut:
			qnaHandler.UpdateUserRole(w, r)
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

	log.Println("Server running on http://localhost:8080...")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
