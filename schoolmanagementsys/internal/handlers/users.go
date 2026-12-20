package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func getenv(key string) string { return os.Getenv(key) }

type loginIdentity struct {
	id         uuid.UUID
	role       string
	name       string
	hash       string
	active     bool
	schoolID   uuid.NullUUID
	schoolName string
	schoolCode string
	schoolStat string
}

func (h *Apiconfig) findLoginUser(r *http.Request, identifier, schoolCode string) (loginIdentity, error) {
	var row loginIdentity
	var rows *sql.Rows
	var err error
	if strings.HasPrefix(strings.ToUpper(identifier), "ADM-") {
		rows, err = h.DBConn.QueryContext(r.Context(), `
			SELECT u.id, u.role, u.name, u.password_hash, u.active, u.school_id, s.name, s.code, s.status
			FROM students st
			JOIN users u ON u.id = st.user_id
			JOIN schools s ON s.id = st.school_id
			WHERE UPPER(st.admission_number) = UPPER($1)
			  AND ($2 = '' OR LOWER(s.code) = $2)
			LIMIT 2`, identifier, schoolCode)
	} else {
		rows, err = h.DBConn.QueryContext(r.Context(), `
			SELECT u.id, u.role, u.name, u.password_hash, u.active, u.school_id,
			       COALESCE(s.name, ''), COALESCE(s.code, ''), COALESCE(s.status, '')
			FROM users u
			LEFT JOIN schools s ON s.id = u.school_id
			WHERE u.phone_number = $1
			  AND ($2 = '' OR LOWER(COALESCE(s.code, '')) = $2)
			LIMIT 2`, identifier, schoolCode)
	}
	if err != nil {
		return row, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
		if count > 1 {
			return row, errors.New("account exists in more than one school; enter the school code")
		}
		if err := rows.Scan(&row.id, &row.role, &row.name, &row.hash, &row.active, &row.schoolID, &row.schoolName, &row.schoolCode, &row.schoolStat); err != nil {
			return row, err
		}
	}
	if err := rows.Err(); err != nil {
		return row, err
	}
	if count == 0 {
		return row, sql.ErrNoRows
	}
	return row, nil
}

func (h *Apiconfig) loginResponse(r *http.Request, identity loginIdentity) (map[string]any, string, error) {
	var mustChange bool
	_ = h.DBConn.QueryRowContext(r.Context(),
		`SELECT COALESCE((SELECT must_change_password FROM user_password_state WHERE user_id=$1), FALSE)`,
		identity.id).Scan(&mustChange)
	token, err := auth.CreateJWT(identity.id, identity.role, mustChange)
	if err != nil {
		return nil, "", err
	}
	response := map[string]any{
		"message":            "Login successful",
		"role":               identity.role,
		"name":               identity.name,
		"mustChangePassword": mustChange,
	}
	if identity.schoolID.Valid {
		response["school"] = map[string]any{
			"id":   identity.schoolID.UUID,
			"name": identity.schoolName,
			"code": identity.schoolCode,
		}
	}
	return response, token, nil
}

func (h *Apiconfig) recordLoginEvent(r *http.Request, identity loginIdentity, success bool, identifier string) {
	var schoolArg any
	if identity.schoolID.Valid {
		schoolArg = identity.schoolID.UUID
	}
	var userArg any
	if identity.id != uuid.Nil {
		userArg = identity.id
	}
	_, _ = h.DBConn.ExecContext(r.Context(),
		`INSERT INTO login_events(school_id,user_id,success,identifier,ip) VALUES($1,$2,$3,$4,$5)`,
		schoolArg, userArg, success, identifier, auth.ClientIP(r))
}

func (h *Apiconfig) finishLogin(w http.ResponseWriter, r *http.Request, identifier, schoolCode string, requireStudentAdmission bool) {
	identifier = strings.TrimSpace(identifier)
	schoolCode = strings.ToLower(strings.TrimSpace(schoolCode))
	ip := auth.ClientIP(r)
	limiter := h.LoginLimiter
	key := ip + "|" + strings.ToLower(identifier)
	if limiter != nil {
		if blocked, _ := limiter.Blocked(key); blocked {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "too many failed sign-in attempts; try again later", http.StatusTooManyRequests)
			return
		}
		if blocked, _ := limiter.Blocked(ip); blocked {
			http.Error(w, "too many failed sign-in attempts; try again later", http.StatusTooManyRequests)
			return
		}
	}
	if identifier == "" {
		http.Error(w, "username is required", http.StatusBadRequest)
		return
	}
	if requireStudentAdmission && !strings.HasPrefix(strings.ToUpper(identifier), "ADM-") {
		http.Error(w, "invalid username or password", http.StatusUnauthorized)
		return
	}
	identity, err := h.findLoginUser(r, identifier, schoolCode)
	if err != nil {
		if limiter != nil {
			limiter.Fail(key)
			limiter.Fail(ip)
		}
		h.recordLoginEvent(r, identity, false, identifier)
		if strings.Contains(err.Error(), "more than one school") {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, "invalid username or password", http.StatusUnauthorized)
		return
	}
	password := ""
	if body, ok := r.Context().Value(passwordContextKey{}).(string); ok {
		password = body
	}
	if !identity.active || !auth.ValidatePassword([]byte(identity.hash), []byte(password)) {
		if limiter != nil {
			limiter.Fail(key)
			limiter.Fail(ip)
		}
		h.recordLoginEvent(r, identity, false, identifier)
		http.Error(w, "invalid username or password", http.StatusUnauthorized)
		return
	}
	if identity.role != "superadmin" {
		if !identity.schoolID.Valid || identity.schoolStat != "active" {
			h.recordLoginEvent(r, identity, false, identifier)
			http.Error(w, "this school is suspended; contact the platform administrator", http.StatusForbidden)
			return
		}
	}
	if limiter != nil {
		limiter.Reset(key)
	}
	response, token, err := h.loginResponse(r, identity)
	if err != nil {
		http.Error(w, "failed to generate token", http.StatusInternalServerError)
		return
	}
	auth.SetSessionCookie(w, token)
	auth.SetCSRFCookie(w)
	h.recordLoginEvent(r, identity, true, identifier)
	h.auditSystem(r.Context(), func() uuid.UUID {
		if identity.schoolID.Valid {
			return identity.schoolID.UUID
		}
		return uuid.Nil
	}(), identity.id, identity.role, "login", "user", identity.id.String(), map[string]any{"identifier": identifier})
	writeJSON(w, response)
}

type passwordContextKey struct{}

func (h *Apiconfig) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username    string `json:"username"`
		Phonenumber string `json:"phoneNumber"`
		Password    string `json:"password"`
		SchoolCode  string `json:"schoolCode"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	identifier := strings.TrimSpace(req.Username)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Phonenumber)
	}
	ctx := contextWithPassword(r.Context(), req.Password)
	h.finishLogin(w, r.WithContext(ctx), identifier, req.SchoolCode, false)
}

func contextWithPassword(ctx context.Context, password string) context.Context {
	return context.WithValue(ctx, passwordContextKey{}, password)
}

func (h *Apiconfig) StudentsLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password        string `json:"password"`
		AdmissionNumber string `json:"adminNo"`
		SchoolCode      string `json:"schoolCode"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx := contextWithPassword(r.Context(), req.Password)
	h.finishLogin(w, r.WithContext(ctx), req.AdmissionNumber, req.SchoolCode, true)
}

func (h *Apiconfig) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSessionCookie(w)
	http.SetCookie(w, &http.Cookie{
		Name: "csrf", Value: "", HttpOnly: false, Path: "/", MaxAge: -1,
		Secure:   strings.ToLower(os.Getenv("COOKIE_SECURE")) != "false",
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Apiconfig) GetSession(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == uuid.Nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var (
		role               string
		name               string
		active             bool
		mustChange         bool
		schoolID           uuid.NullUUID
		schoolName         string
		schoolCode         string
		schoolLevel        string
		schoolLocation     string
		schoolLogo         string
		setupCompleted     bool
		subscriptionStatus string
	)
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT u.role, u.name, u.active, u.school_id,
		       COALESCE(s.name, ''), COALESCE(s.code, ''), COALESCE(s.level, ''),
		       COALESCE(s.location, ''), COALESCE(s.logo, ''), COALESCE(s.setup_completed, FALSE),
		       COALESCE(s.subscription_status, ''),
		       COALESCE(p.must_change_password, FALSE)
		FROM users u
		LEFT JOIN schools s ON s.id = u.school_id
		LEFT JOIN user_password_state p ON p.user_id = u.id
		WHERE u.id = $1`, uid).Scan(
		&role, &name, &active, &schoolID,
		&schoolName, &schoolCode, &schoolLevel, &schoolLocation, &schoolLogo, &setupCompleted,
		&subscriptionStatus, &mustChange)
	if err != nil {
		http.Error(w, "session user not found", http.StatusUnauthorized)
		return
	}
	response := map[string]any{
		"role":               role,
		"name":               name,
		"mustChangePassword": mustChange,
	}
	if schoolID.Valid {
		response["school"] = map[string]any{
			"id":                 schoolID.UUID,
			"name":               schoolName,
			"code":               schoolCode,
			"level":              schoolLevel,
			"location":           schoolLocation,
			"logo":               schoolLogo,
			"setupCompleted":     setupCompleted,
			"subscriptionStatus": subscriptionStatus,
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, response)
}

func (h *Apiconfig) CreateUser(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	type request struct {
		Name        string `json:"name"`
		Phonenumber string `json:"phoneNumber"`
		Password    string `json:"password"`
		Role        string `json:"role"`
	}
	var req request
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Phonenumber = strings.TrimSpace(req.Phonenumber)
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.Role == "" {
		req.Role = "student"
	}
	if req.Role != "admin" && req.Role != "teacher" && req.Role != "student" {
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	}
	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}
	phone := sql.NullString{}
	if req.Phonenumber != "" {
		phone = sql.NullString{String: req.Phonenumber, Valid: true}
	} else if req.Role == "admin" || req.Role == "teacher" {
		http.Error(w, "phone number is required", http.StatusBadRequest)
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	user, err := h.DB.WithTx(tx).CreateUser(r.Context(), database.CreateUserParams{
		Name:         req.Name,
		PhoneNumber:  phone,
		PasswordHash: hash,
		Role:         req.Role,
		SchoolID:     uuid.NullUUID{UUID: school, Valid: true},
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "users_school_phone") || strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			http.Error(w, "this phone number is already registered in this school", http.StatusConflict)
			return
		}
		log.Printf("create user: %v", err)
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password) VALUES($1,TRUE) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, user.ID); err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "user.create", "user", user.ID.String(), map[string]any{"role": req.Role, "name": req.Name})
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"id":              user.ID,
		"name":            user.Name,
		"phoneNumber":     req.Phonenumber,
		"role":            user.Role,
		"defaultPassword": password,
	})
}

func (h *Apiconfig) GetAllUsers(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	type UserResponse struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		Phonenumber string    `json:"phoneNumber"`
		Role        string    `json:"role"`
		Active      bool      `json:"active"`
	}
	role := r.URL.Query().Get("role")
	if role != "" && role != "admin" && role != "teacher" && role != "student" {
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	}
	rows, err := h.DBConn.QueryContext(r.Context(),
		`SELECT id, name, COALESCE(phone_number,''), role, active FROM users WHERE school_id=$1 ORDER BY created_at DESC`, school)
	if err != nil {
		http.Error(w, "failed to get users", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	res := make([]UserResponse, 0)
	for rows.Next() {
		var u UserResponse
		if err := rows.Scan(&u.ID, &u.Name, &u.Phonenumber, &u.Role, &u.Active); err != nil {
			http.Error(w, "failed to read users", http.StatusInternalServerError)
			return
		}
		if role != "" && u.Role != role {
			continue
		}
		res = append(res, u)
	}
	writeJSON(w, res)
}

func (h *Apiconfig) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if id == userID(r) && !req.Active {
		http.Error(w, "you cannot deactivate your own account", http.StatusBadRequest)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(),
		`UPDATE users SET active=$3 WHERE id=$1 AND school_id=$2 AND role <> 'superadmin'`, id, school, req.Active)
	if err != nil {
		http.Error(w, "could not update user", http.StatusInternalServerError)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	h.audit(r, school, "user.status", "user", id.String(), map[string]any{"active": req.Active})
	writeJSON(w, map[string]any{"id": id, "active": req.Active})
}

func (h *Apiconfig) ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(),
		`UPDATE users SET password_hash=$3 WHERE id=$1 AND school_id=$2 AND role <> 'superadmin'`, id, school, hash)
	if err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`INSERT INTO user_password_state(user_id,must_change_password,updated_at) VALUES($1,TRUE,NOW())
		 ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, id); err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "user.password_reset", "user", id.String(), nil)
	writeJSON(w, map[string]string{"message": "Password reset; the user must change it at next sign-in", "defaultPassword": password})
}
