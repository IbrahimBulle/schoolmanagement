package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type Apiconfig struct {
	DB     database.Queries
	DBConn *sql.DB
}

func (h *Apiconfig) GetSession(w http.ResponseWriter, r *http.Request) {
	value := r.Context().Value(auth.UserIDKey)
	roleValue := r.Context().Value(auth.UserRoleKey)

	userID, ok := value.(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	role, ok := roleValue.(string)
	if !ok || role == "" {
		http.Error(w, "invalid user role", http.StatusUnauthorized)
		return
	}

	var name string
	err := h.DBConn.QueryRowContext(
		r.Context(),
		`SELECT name FROM users WHERE id = $1`,
		userID,
	).Scan(&name)

	if err != nil {
		http.Error(w, "session user not found", http.StatusUnauthorized)
		return
	}

	var mustChange bool
	err = h.DBConn.QueryRowContext(
		r.Context(),
		`SELECT COALESCE(
			(SELECT must_change_password
			 FROM user_password_state
			 WHERE user_id = $1),
			FALSE
		)`,
		userID,
	).Scan(&mustChange)

	if err != nil {
		http.Error(w, "could not load session", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")

	response := map[string]any{
		"role":               role,
		"name":               name,
		"mustChangePassword": mustChange,
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		return
	}
}

func (h *Apiconfig) CreateUser(w http.ResponseWriter, r *http.Request) {
	type request struct {
		Name        string `json:"name"`
		Phonenumber string `json:"phoneNumber"`
		Password    string `json:"password"`
		Role        string `json:"role"`
	}

	type response struct {
		Name            string `json:"name"`
		Phonenumber     string `json:"phoneNumber"`
		Role            string `json:"role"`
		DefaultPassword string `json:"defaultPassword"`
	}

	var req request

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	if req.Role == "" {
		req.Role = "student"
	}

	if req.Role != "admin" &&
		req.Role != "teacher" &&
		req.Role != "student" {
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	}

	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}

	phone := sql.NullString{
		Valid: false,
	}

	// Only admin and teacher require a phone number.
	if req.Role == "admin" || req.Role == "teacher" {
		if req.Phonenumber == "" {
			http.Error(w, "phone number is required", http.StatusBadRequest)
			return
		}

		phone = sql.NullString{
			String: req.Phonenumber,
			Valid:  true,
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Println("failed to hash password:", err)
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}

	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	user, err := h.DB.WithTx(tx).CreateUser(
		r.Context(),
		database.CreateUserParams{
			Name:         req.Name,
			PhoneNumber:  phone,
			PasswordHash: string(hash),
			Role:         req.Role,
		},
	)

	if err != nil {
		log.Println("failed to create user:", err)
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password) VALUES($1,TRUE) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, user.ID); err != nil {
		log.Println("failed to require initial password change:", err)
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(response{
		Name:            req.Name,
		Phonenumber:     req.Phonenumber,
		Role:            req.Role,
		DefaultPassword: password,
	})
}

func (h *Apiconfig) GetAdminBootstrapStatus(w http.ResponseWriter, r *http.Request) {
	var hasAdmin bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE role='admin')`).Scan(&hasAdmin); err != nil {
		http.Error(w, "could not check first administrator setup", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"available": !hasAdmin})
}

func (h *Apiconfig) BootstrapAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		PhoneNumber string `json:"phoneNumber"`
		Password    string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	if req.Name == "" || req.PhoneNumber == "" || req.Password == "" {
		http.Error(w, "name, phone number, and password are required", http.StatusBadRequest)
		return
	}
	if !auth.IsStrongPassword(req.Password) {
		http.Error(w, "password must be at least 8 characters and contain uppercase, lowercase, number, and special character", http.StatusBadRequest)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "could not create administrator", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not create administrator", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		http.Error(w, "could not create administrator", http.StatusInternalServerError)
		return
	}
	var hasAdmin bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE role='admin')`).Scan(&hasAdmin); err != nil {
		http.Error(w, "could not check first administrator setup", http.StatusInternalServerError)
		return
	}
	if hasAdmin {
		http.Error(w, "an administrator account already exists", http.StatusConflict)
		return
	}
	_, err = h.DB.WithTx(tx).CreateUser(r.Context(), database.CreateUserParams{
		Name:         req.Name,
		PhoneNumber:  sql.NullString{String: req.PhoneNumber, Valid: true},
		PasswordHash: string(hash),
		Role:         "admin",
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			http.Error(w, "this phone number is already registered", http.StatusConflict)
			return
		}
		http.Error(w, "could not create administrator", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not finish administrator setup", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "First administrator created"})
}

func (h *Apiconfig) Login(w http.ResponseWriter, r *http.Request) {
	type request struct {
		Username    string `json:"username"`
		Phonenumber string `json:"phoneNumber"`
		Password    string `json:"password"`
	}
	var req request
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		username = strings.TrimSpace(req.Phonenumber) // Keep existing clients working.
	}

	var user database.User
	var lookupErr error
	if strings.HasPrefix(strings.ToUpper(username), "ADM-") {
		student, err := h.DB.GetStudentByAdminNumber(r.Context(), strings.ToUpper(username))
		if err == nil {
			user, lookupErr = h.DB.GetUser(r.Context(), student.UserID)
		} else {
			lookupErr = err
		}
	} else if username != "" {
		user, lookupErr = h.DB.GetUserByPhone(r.Context(), sql.NullString{String: username, Valid: true})
	}
	if lookupErr != nil || !auth.ValidatePassword([]byte(user.PasswordHash), []byte(req.Password)) {
		http.Error(w, "invalid username or password", http.StatusUnauthorized)
		return
	}

	var mustChange bool
	_ = h.DBConn.QueryRowContext(r.Context(), `SELECT COALESCE((SELECT must_change_password FROM user_password_state WHERE user_id=$1),FALSE)`, user.ID).Scan(&mustChange)
	token, err := auth.CreateJWT(user.ID, user.Role, mustChange)
	if err != nil {
		http.Error(w, "failed to generate token", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		Path:     "/",
		MaxAge:   3600,
	})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"message":            "Login successful",
		"role":               user.Role,
		"name":               user.Name,
		"mustChangePassword": mustChange,
	})
}

func (h *Apiconfig) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		Path:     "/",
		MaxAge:   -1,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Apiconfig) GetAllUsers(w http.ResponseWriter, r *http.Request) {
	type UserResponse struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		Phonenumber string    `json:"phoneNumber"`
		Role        string    `json:"role"`
	}

	role := r.URL.Query().Get("role")

	if role != "" &&
		role != "admin" &&
		role != "teacher" &&
		role != "student" {
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	}

	users, err := h.DB.GetAllUsers(r.Context())
	if err != nil {
		log.Printf("GetAllUsers failed: %v", err)
		http.Error(w, "failed to get users", http.StatusInternalServerError)
		return
	}

	res := make([]UserResponse, 0)

	for _, u := range users {
		if role != "" && u.Role != role {
			continue
		}

		res = append(res, UserResponse{
			ID:          uuid.UUID(u.ID),
			Name:        u.Name,
			Phonenumber: u.PhoneNumber.String,
			Role:        u.Role,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (h *Apiconfig) StudentsLogin(w http.ResponseWriter, r *http.Request) {
	type request struct {
		Password        string `json:"password"`
		AdmissionNumber string `json:"adminNo"`
	}
	var req request
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	student, err := h.DB.GetStudentByAdminNumber(r.Context(), req.AdmissionNumber)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	user, err := h.DB.GetUser(r.Context(), student.UserID)

	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	err = bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(req.Password),
	)
	if err != nil {
		http.Error(w, "invalid admission number or password", http.StatusUnauthorized)
		return
	}
	var mustChange bool
	_ = h.DBConn.QueryRowContext(r.Context(), `SELECT COALESCE((SELECT must_change_password FROM user_password_state WHERE user_id=$1),FALSE)`, user.ID).Scan(&mustChange)
	token, err := auth.CreateJWT(user.ID, user.Role, mustChange)
	if err != nil {
		http.Error(w, "failed to generate token", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		Path:     "/",
		MaxAge:   3600,
	})
	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]any{
		"token":              token,
		"role":               user.Role,
		"name":               user.Name,
		"mustChangePassword": mustChange,
	})

}
