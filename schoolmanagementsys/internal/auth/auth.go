package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type contextKey string

const UserIDKey contextKey = "userID"
const UserRoleKey contextKey = "userRole"
const SchoolIDKey contextKey = "schoolID"

var authDB *sql.DB

// Init gives the auth middleware a database handle so every request checks the
// live user state (active flag, role, school status) instead of trusting stale
// token claims.
func Init(db *sql.DB) { authDB = db }

func IsStrongPassword(password string) bool {
	if len(password) < 8 {
		return false
	}
	var hasUpper, hasLower, hasNumber, hasSpecial bool
	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		}
	}
	return hasUpper && hasLower && hasNumber && hasSpecial
}

func ValidatePassword(hash []byte, password []byte) bool {
	return bcrypt.CompareHashAndPassword(hash, password) == nil
}

func CreateJWT(userID uuid.UUID, role string, mustChangePassword ...bool) (string, error) {
	claims := jwt.MapClaims{
		"sub":  userID.String(),
		"role": role,
		"iat":  time.Now().Unix(),
		"exp":  time.Now().Add(24 * time.Hour).Unix(),
	}
	if len(mustChangePassword) > 0 && mustChangePassword[0] {
		claims["must_change_password"] = true
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return "", fmt.Errorf("JWT_SECRET is not set")
	}
	return token.SignedString([]byte(secret))
}

func ValidateJWT(tokenString string) (*jwt.Token, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return nil, fmt.Errorf("JWT_SECRET is not set")
	}
	token, err := jwt.Parse(tokenString, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	return token, nil
}

type sessionState struct {
	role               string
	schoolID           uuid.UUID
	active             bool
	schoolStatus       sql.NullString
	mustChangePassword bool
}

func loadSessionState(ctx context.Context, userID uuid.UUID) (sessionState, error) {
	var state sessionState
	var schoolID uuid.NullUUID
	err := authDB.QueryRowContext(ctx, `
		SELECT u.role, u.school_id, u.active, s.status,
		       COALESCE(p.must_change_password, FALSE)
		FROM users u
		LEFT JOIN schools s ON s.id = u.school_id
		LEFT JOIN user_password_state p ON p.user_id = u.id
		WHERE u.id = $1`, userID).Scan(
		&state.role, &schoolID, &state.active, &state.schoolStatus, &state.mustChangePassword,
	)
	if err != nil {
		return state, err
	}
	if schoolID.Valid {
		state.schoolID = schoolID.UUID
	}
	return state, nil
}

// Auth validates the session cookie, loads the live user state from the
// database, enforces CSRF for mutating requests and puts identity in context.
func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		token, err := ValidateJWT(cookie.Value)
		if err != nil {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			http.Error(w, "invalid token claims", http.StatusUnauthorized)
			return
		}
		sub, _ := claims["sub"].(string)
		userID, err := uuid.Parse(sub)
		if err != nil {
			http.Error(w, "invalid token claims", http.StatusUnauthorized)
			return
		}
		if authDB == nil {
			http.Error(w, "server not ready", http.StatusInternalServerError)
			return
		}
		state, err := loadSessionState(r.Context(), userID)
		if err != nil {
			http.Error(w, "session expired", http.StatusUnauthorized)
			return
		}
		if !state.active {
			http.Error(w, "account disabled", http.StatusForbidden)
			return
		}
		if state.role != "superadmin" {
			if !state.schoolStatus.Valid || state.schoolStatus.String != "active" {
				http.Error(w, "school is suspended; contact the platform administrator", http.StatusForbidden)
				return
			}
			if state.schoolID == uuid.Nil {
				http.Error(w, "account is not linked to a school", http.StatusForbidden)
				return
			}
		}

		// CSRF: double-submit token for every authenticated state change.
		if isMutating(r.Method) && !strings.HasPrefix(r.URL.Path, "/mpesa") {
			header := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
			csrfCookie, cerr := r.Cookie("csrf")
			if cerr != nil || header == "" || csrfCookie.Value == "" || header != csrfCookie.Value {
				http.Error(w, "invalid CSRF token", http.StatusForbidden)
				return
			}
		}

		if state.mustChangePassword {
			allowed := (r.URL.Path == "/me/password" && r.Method == http.MethodPut) ||
				(r.URL.Path == "/session" && r.Method == http.MethodGet) ||
				(r.URL.Path == "/logout" && r.Method == http.MethodPost)
			if !allowed {
				http.Error(w, "password change required", http.StatusForbidden)
				return
			}
		}

		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		ctx = context.WithValue(ctx, UserRoleKey, state.role)
		ctx = context.WithValue(ctx, SchoolIDKey, state.schoolID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// SchoolID returns the authenticated user's school. Superadmin has uuid.Nil.
func SchoolID(r *http.Request) uuid.UUID {
	id, _ := r.Context().Value(SchoolIDKey).(uuid.UUID)
	return id
}

func UserID(r *http.Request) uuid.UUID {
	id, _ := r.Context().Value(UserIDKey).(uuid.UUID)
	return id
}

func Role(r *http.Request) string {
	role, _ := r.Context().Value(UserRoleKey).(string)
	return role
}

func RequireRoles(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(UserRoleKey).(string)
			if !allowed[role] {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequireAdmin(next http.Handler) http.Handler {
	return RequireRoles("admin")(next)
}

func RequireSuperAdmin(next http.Handler) http.Handler {
	return RequireRoles("superadmin")(next)
}

func RequireTeacher(next http.Handler) http.Handler {
	return RequireRoles("teacher")(next)
}

func RequireStudent(next http.Handler) http.Handler {
	return RequireRoles("student")(next)
}

// SchoolHandler rejects users that have no school (for example superadmin).
func SchoolHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if SchoolID(r) == uuid.Nil {
			http.Error(w, "school context required", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func secureCookies() bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE")))
	if value == "" {
		return true
	}
	return value != "false" && value != "0"
}

// SetSessionCookie writes the HttpOnly session cookie.
func SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		HttpOnly: true,
		Secure:   secureCookies(),
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
		MaxAge:   24 * 60 * 60,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		HttpOnly: true,
		Secure:   secureCookies(),
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
		MaxAge:   -1,
	})
}

// SetCSRFCookie writes a readable double-submit CSRF cookie.
func SetCSRFCookie(w http.ResponseWriter) string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Printf("csrf token generation failed: %v", err)
	}
	token := hex.EncodeToString(buf)
	http.SetCookie(w, &http.Cookie{
		Name:     "csrf",
		Value:    token,
		HttpOnly: false,
		Secure:   secureCookies(),
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
		MaxAge:   24 * 60 * 60,
	})
	return token
}
