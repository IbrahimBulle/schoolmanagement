package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/google/uuid"
)

type schoolInfo struct {
	ID                    uuid.UUID  `json:"id"`
	Name                  string     `json:"name"`
	Code                  string     `json:"code"`
	Level                 string     `json:"level"`
	Location              string     `json:"location"`
	Contact               string     `json:"contact"`
	Logo                  string     `json:"logo"`
	Status                string     `json:"status"`
	PlanID                *uuid.UUID `json:"planId"`
	PlanName              string     `json:"planName"`
	SubscriptionStatus    string     `json:"subscriptionStatus"`
	SubscriptionExpiresAt *string    `json:"subscriptionExpiresAt"`
	SetupCompleted        bool       `json:"setupCompleted"`
	MpesaBaseURL          string     `json:"mpesaBaseUrl"`
	MpesaShortcode        string     `json:"mpesaShortcode"`
	MpesaPasskey          string     `json:"mpesaPasskey"`
	MpesaConsumerKey      string     `json:"mpesaConsumerKey"`
	MpesaConsumerSecret   string     `json:"mpesaConsumerSecret"`
	MpesaTransactionType  string     `json:"mpesaTransactionType"`
	MpesaConfigured       bool       `json:"mpesaConfigured"`
}

func scanSchoolRow(scanner interface{ Scan(...any) error }) (schoolInfo, error) {
	var s schoolInfo
	var planID uuid.NullUUID
	var expires sql.NullTime
	err := scanner.Scan(&s.ID, &s.Name, &s.Code, &s.Level, &s.Location, &s.Contact, &s.Logo,
		&s.Status, &planID, &s.PlanName, &s.SubscriptionStatus, &expires, &s.SetupCompleted,
		&s.MpesaBaseURL, &s.MpesaShortcode, &s.MpesaPasskey, &s.MpesaConsumerKey, &s.MpesaConsumerSecret, &s.MpesaTransactionType)
	if err != nil {
		return s, err
	}
	s.MpesaConfigured = s.MpesaShortcode != "" && s.MpesaPasskey != "" && s.MpesaConsumerKey != "" && s.MpesaConsumerSecret != ""
	if planID.Valid {
		id := planID.UUID
		s.PlanID = &id
	}
	if expires.Valid {
		v := expires.Time.Format("2006-01-02")
		s.SubscriptionExpiresAt = &v
	}
	return s, nil
}

const schoolSelectColumns = `
	s.id, s.name, s.code, s.level, s.location, s.contact, s.logo, s.status,
	s.plan_id, COALESCE(p.name, ''), s.subscription_status, s.subscription_expires_at, s.setup_completed,
	s.mpesa_base_url, s.mpesa_shortcode, s.mpesa_passkey, s.mpesa_consumer_key, s.mpesa_consumer_secret, s.mpesa_transaction_type`

func (h *Apiconfig) GetSchoolSettings(w http.ResponseWriter, r *http.Request) {
	row := h.DBConn.QueryRowContext(r.Context(), `
		SELECT `+schoolSelectColumns+`
		FROM schools s LEFT JOIN subscription_plans p ON p.id = s.plan_id
		WHERE s.id = $1`, schoolID(r))
	school, err := scanSchoolRow(row)
	if err != nil {
		http.Error(w, "could not load school settings", http.StatusInternalServerError)
		return
	}
	writeJSON(w, school)
}

func validateLogo(logo string) error {
	if logo == "" {
		return nil
	}
	if len(logo) > 1_400_000 {
		return errors.New("logo is too large; use an image under 1 MB")
	}
	allowed := []string{"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/webp;base64,", "data:image/svg+xml;base64,"}
	ok := false
	for _, prefix := range allowed {
		if strings.HasPrefix(logo, prefix) {
			ok = true
			break
		}
	}
	if !ok {
		return errors.New("logo must be a PNG, JPEG, WebP or SVG image")
	}
	return nil
}

func (h *Apiconfig) UpdateSchoolSettings(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name                 string  `json:"name"`
		Level                string  `json:"level"`
		Location             string  `json:"location"`
		Contact              string  `json:"contact"`
		Logo                 string  `json:"logo"`
		MpesaBaseURL         *string `json:"mpesaBaseUrl"`
		MpesaShortcode       *string `json:"mpesaShortcode"`
		MpesaPasskey         *string `json:"mpesaPasskey"`
		MpesaConsumerKey     *string `json:"mpesaConsumerKey"`
		MpesaConsumerSecret  *string `json:"mpesaConsumerSecret"`
		MpesaTransactionType *string `json:"mpesaTransactionType"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 120 {
		http.Error(w, "school name is required and must be under 120 characters", http.StatusBadRequest)
		return
	}
	if err := validateLogo(req.Logo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := h.DBConn.ExecContext(r.Context(), `
		UPDATE schools SET name=$2, level=$3, location=$4, contact=$5, logo=$6, updated_at=NOW()
		WHERE id=$1`, school, req.Name, strings.TrimSpace(req.Level), strings.TrimSpace(req.Location), strings.TrimSpace(req.Contact), req.Logo); err != nil {
		http.Error(w, "could not save school settings", http.StatusInternalServerError)
		return
	}
	if req.MpesaShortcode != nil || req.MpesaPasskey != nil || req.MpesaConsumerKey != nil || req.MpesaConsumerSecret != nil || req.MpesaBaseURL != nil || req.MpesaTransactionType != nil {
		str := func(p *string) string {
			if p == nil {
				return ""
			}
			return strings.TrimSpace(*p)
		}
		baseURL := strings.TrimRight(str(req.MpesaBaseURL), "/")
		if baseURL == "" {
			baseURL = "https://sandbox.safaricom.co.ke"
		}
		if !strings.HasPrefix(baseURL, "https://") {
			http.Error(w, "M-Pesa base URL must start with https://", http.StatusBadRequest)
			return
		}
		txType := str(req.MpesaTransactionType)
		if txType == "" {
			txType = "CustomerPayBillOnline"
		}
		if _, err := h.DBConn.ExecContext(r.Context(), `
			UPDATE schools SET mpesa_base_url=$2, mpesa_shortcode=$3, mpesa_passkey=$4,
			       mpesa_consumer_key=$5, mpesa_consumer_secret=$6, mpesa_transaction_type=$7, updated_at=NOW()
			WHERE id=$1`, school, baseURL, str(req.MpesaShortcode), str(req.MpesaPasskey), str(req.MpesaConsumerKey), str(req.MpesaConsumerSecret), txType); err != nil {
			http.Error(w, "could not save M-Pesa settings", http.StatusInternalServerError)
			return
		}
	}
	h.audit(r, school, "school.settings.update", "school", school.String(), map[string]any{"name": req.Name})
	h.GetSchoolSettings(w, r)
}

type setupTermInput struct {
	Name      string `json:"name"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

// CompleteSchoolSetup runs the guided onboarding: school profile, terms,
// classes and subjects in one transaction, then marks setup complete.
func (h *Apiconfig) CompleteSchoolSetup(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name     string           `json:"name"`
		Level    string           `json:"level"`
		Location string           `json:"location"`
		Contact  string           `json:"contact"`
		Logo     string           `json:"logo"`
		Terms    []setupTermInput `json:"terms"`
		Classes  []string         `json:"classes"`
		Subjects []string         `json:"subjects"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "school name is required", http.StatusBadRequest)
		return
	}
	if err := validateLogo(req.Logo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not start setup", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE schools SET name=$2, level=$3, location=$4, contact=$5, logo=$6, updated_at=NOW() WHERE id=$1`,
		school, req.Name, strings.TrimSpace(req.Level), strings.TrimSpace(req.Location), strings.TrimSpace(req.Contact), req.Logo); err != nil {
		http.Error(w, "could not save school profile", http.StatusInternalServerError)
		return
	}
	termsCreated := 0
	for _, t := range req.Terms {
		name := strings.TrimSpace(t.Name)
		if name == "" || t.StartDate == "" || t.EndDate == "" {
			continue
		}
		var start, end sql.NullTime
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO terms(name, year, start_date, end_date, school_id)
			VALUES($1, EXTRACT(YEAR FROM $2::date)::int, $2::date, $3::date, $4)
			ON CONFLICT (school_id, name, year) DO NOTHING`,
			name, t.StartDate, t.EndDate, school); err != nil {
			_ = start
			_ = end
			http.Error(w, "could not create terms; check dates and names (Term 1, Term 2, Term 3)", http.StatusBadRequest)
			return
		}
		termsCreated++
	}
	classesCreated := 0
	for _, className := range req.Classes {
		className = strings.TrimSpace(className)
		if className == "" {
			continue
		}
		result, err := tx.ExecContext(r.Context(), `INSERT INTO classes(name, school_id) VALUES($1,$2) ON CONFLICT (school_id, name) DO NOTHING`, className, school)
		if err != nil {
			http.Error(w, "could not create classes", http.StatusInternalServerError)
			return
		}
		if n, _ := result.RowsAffected(); n > 0 {
			classesCreated++
		}
	}
	unitsCreated := 0
	for _, unitName := range req.Subjects {
		unitName = strings.TrimSpace(unitName)
		if unitName == "" {
			continue
		}
		result, err := tx.ExecContext(r.Context(), `INSERT INTO units(name, school_id) VALUES($1,$2) ON CONFLICT (school_id, name) DO NOTHING`, unitName, school)
		if err != nil {
			http.Error(w, "could not create subjects", http.StatusInternalServerError)
			return
		}
		if n, _ := result.RowsAffected(); n > 0 {
			unitsCreated++
		}
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE schools SET setup_completed=TRUE, updated_at=NOW() WHERE id=$1`, school); err != nil {
		http.Error(w, "could not finish setup", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not finish setup", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "school.setup.complete", "school", school.String(), map[string]any{
		"terms": termsCreated, "classes": classesCreated, "subjects": unitsCreated,
	})
	writeJSON(w, map[string]any{
		"message": "School setup complete", "termsCreated": termsCreated,
		"classesCreated": classesCreated, "subjectsCreated": unitsCreated,
	})
}

// Keep imports used by helper functions in this file.
var _ = auth.Role
var _ = json.Marshal
