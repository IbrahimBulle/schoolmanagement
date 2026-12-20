package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type Apiconfig struct {
	DB           database.Queries
	DBConn       *sql.DB
	LoginLimiter *auth.LoginLimiter
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := decoder.Decode(dst); err != nil {
		return errors.New("invalid request body")
	}
	return nil
}

func schoolID(r *http.Request) uuid.UUID {
	return auth.SchoolID(r)
}

func userID(r *http.Request) uuid.UUID {
	return auth.UserID(r)
}

// audit records an important action. Audit failures are logged but never block
// the user's request.
func (h *Apiconfig) audit(r *http.Request, school uuid.UUID, action, entityType, entityID string, details any) {
	var detailsJSON []byte
	if details != nil {
		if encoded, err := json.Marshal(details); err == nil {
			detailsJSON = encoded
		}
	}
	if detailsJSON == nil {
		detailsJSON = []byte("{}")
	}
	var schoolArg any
	if school != uuid.Nil {
		schoolArg = school
	}
	var userArg any
	if uid := userID(r); uid != uuid.Nil {
		userArg = uid
	}
	_, err := h.DBConn.ExecContext(r.Context(),
		`INSERT INTO audit_logs(school_id,user_id,actor_role,action,entity_type,entity_id,details,ip)
		 VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
		schoolArg, userArg, auth.Role(r), action, entityType, entityID, string(detailsJSON), auth.ClientIP(r))
	if err != nil {
		log.Printf("audit log failed: %s: %v", action, err)
	}
}

func (h *Apiconfig) auditSystem(ctx context.Context, school uuid.UUID, userID uuid.UUID, role, action, entityType, entityID string, details any) {
	var detailsJSON []byte
	if details != nil {
		if encoded, err := json.Marshal(details); err == nil {
			detailsJSON = encoded
		}
	}
	if detailsJSON == nil {
		detailsJSON = []byte("{}")
	}
	_, _ = h.DBConn.ExecContext(ctx,
		`INSERT INTO audit_logs(school_id,user_id,actor_role,action,entity_type,entity_id,details)
		 VALUES($1,$2,$3,$4,$5,$6,$7::jsonb)`,
		nullUUID(school), nullUUID(userID), role, action, entityType, entityID, string(detailsJSON))
}

func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func defaultStudentPassword() string {
	value := strings.TrimSpace(getenv("DEFAULT_STUDENT_PASSWORD"))
	if value == "" {
		return "Welcome@2026"
	}
	return value
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func isValidUUIDList(ids []uuid.UUID) bool {
	for _, id := range ids {
		if id == uuid.Nil {
			return false
		}
	}
	return true
}
