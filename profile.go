package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// GET /api/profile
func (h *QnaHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}

	user.Subjects = normalizeSortedSubjects(user.Subjects)
	user.Password = ""
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

// PUT /api/profile
func (h *QnaHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _, ok := h.currentUserFromContext(w, r)
	if !ok {
		return
	}

	var req struct {
		Email           string `json:"email"`
		PhoneNo         string `json:"phone_no"`
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Email = strings.TrimSpace(req.Email)
	req.PhoneNo = strings.TrimSpace(req.PhoneNo)
	if req.Email == "" {
		http.Error(w, "Email is required", http.StatusBadRequest)
		return
	}

	var hashedPassword string
	if req.NewPassword != "" {
		if req.CurrentPassword == "" {
			http.Error(w, "Current password is required to set a new password", http.StatusBadRequest)
			return
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.CurrentPassword)); err != nil {
			http.Error(w, "Current password is incorrect", http.StatusUnauthorized)
			return
		}
		hashBytes, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			http.Error(w, "Failed to process new password", http.StatusInternalServerError)
			return
		}
		hashedPassword = string(hashBytes)
	}

	if err := h.userRepo.UpdateProfile(r.Context(), user.RegNo, req.Email, req.PhoneNo, hashedPassword); err != nil {
		http.Error(w, "Failed to update profile (email may already be in use)", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "updated"})
}