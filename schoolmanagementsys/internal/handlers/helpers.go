package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var jsonBufferPool = sync.Pool{
	New: func() any { return bytes.NewBuffer(make([]byte, 0, 4096)) },
}

type Apiconfig struct {
	DB           database.Queries
	DBConn       *sql.DB
	LoginLimiter *auth.LoginLimiter
}

func writeJSON(w http.ResponseWriter, v any) {
	writeJSONStatus(w, http.StatusOK, v)
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	buf := jsonBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer func() {
		if buf.Cap() <= 1<<20 {
			jsonBufferPool.Put(buf)
		}
	}()
	if err := json.NewEncoder(buf).Encode(v); err != nil {
		http.Error(w, "could not encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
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

// audit records an important action. The insert runs in the background so it
// never adds latency to the user's request. Audit failures are only logged.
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
	role := auth.Role(r)
	ip := auth.ClientIP(r)
	payload := string(detailsJSON)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, err := h.DBConn.ExecContext(ctx,
			`INSERT INTO audit_logs(school_id,user_id,actor_role,action,entity_type,entity_id,details,ip)
			 VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
			schoolArg, userArg, role, action, entityType, entityID, payload, ip); err != nil {
			log.Printf("audit log failed: %s: %v", action, err)
		}
	}()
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
