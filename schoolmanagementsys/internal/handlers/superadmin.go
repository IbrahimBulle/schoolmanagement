package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/google/uuid"
)

var schoolCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,30}$`)

// ---------- Bootstrap ----------

func (h *Apiconfig) SuperadminBootstrapStatus(w http.ResponseWriter, r *http.Request) {
	var hasSuperadmin bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE role='superadmin')`).Scan(&hasSuperadmin); err != nil {
		http.Error(w, "could not check setup", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"available": !hasSuperadmin})
}

func (h *Apiconfig) SuperadminBootstrap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		PhoneNumber string `json:"phoneNumber"`
		Password    string `json:"password"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	if req.Name == "" || req.PhoneNumber == "" || req.Password == "" {
		http.Error(w, "name, phone number and password are required", http.StatusBadRequest)
		return
	}
	if !auth.IsStrongPassword(req.Password) {
		http.Error(w, "password must be at least 8 characters and contain uppercase, lowercase, number, and special character", http.StatusBadRequest)
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		http.Error(w, "could not create superadmin", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not create superadmin", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		http.Error(w, "could not create superadmin", http.StatusInternalServerError)
		return
	}
	var exists bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE role='superadmin')`).Scan(&exists); err != nil {
		http.Error(w, "could not check setup", http.StatusInternalServerError)
		return
	}
	if exists {
		http.Error(w, "a superadmin already exists", http.StatusConflict)
		return
	}
	var id uuid.UUID
	if err := tx.QueryRowContext(r.Context(),
		`INSERT INTO users(name, phone_number, password_hash, role, school_id, active) VALUES($1,$2,$3,'superadmin',NULL,TRUE) RETURNING id`,
		req.Name, req.PhoneNumber, hash).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "this phone number is already registered", http.StatusConflict)
			return
		}
		http.Error(w, "could not create superadmin", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not create superadmin", http.StatusInternalServerError)
		return
	}
	writeJSONStatus(w, http.StatusCreated, map[string]string{"message": "Superadmin created. Sign in to continue."})
}

// ---------- Overview ----------

func (h *Apiconfig) SuperadminOverview(w http.ResponseWriter, r *http.Request) {
	var schools, activeSchools, suspendedSchools, students, teachers, admins int
	var revenue, outstanding string
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT
			(SELECT COUNT(*) FROM schools),
			(SELECT COUNT(*) FROM schools WHERE status='active'),
			(SELECT COUNT(*) FROM schools WHERE status='suspended'),
			(SELECT COUNT(*) FROM students),
			(SELECT COUNT(*) FROM teachers),
			(SELECT COUNT(*) FROM users WHERE role='admin'),
			(SELECT COALESCE(SUM(amount),0)::text FROM platform_payments WHERE status='completed'),
			(SELECT COALESCE(SUM(GREATEST(i.amount - COALESCE(p.paid,0),0)),0)::text
			 FROM platform_invoices i
			 LEFT JOIN (SELECT invoice_id, SUM(amount) paid FROM platform_payments
			            WHERE status='completed' AND invoice_id IS NOT NULL GROUP BY invoice_id) p
			   ON p.invoice_id=i.id
			 WHERE i.status='pending')`).Scan(
		&schools, &activeSchools, &suspendedSchools, &students, &teachers, &admins, &revenue, &outstanding)
	if err != nil {
		http.Error(w, "could not load overview", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"schools": schools, "activeSchools": activeSchools, "suspendedSchools": suspendedSchools,
		"students": students, "teachers": teachers, "admins": admins,
		"totalRevenue": revenue, "outstandingBalance": outstanding,
	})
}

// ---------- Schools ----------

func (h *Apiconfig) SuperadminListSchools(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT s.id, s.name, s.code, s.level, s.location, s.contact, s.status,
		       s.plan_id, COALESCE(p.name, ''), COALESCE(p.price::text, '0'),
		       s.subscription_status, s.subscription_expires_at, s.setup_completed, s.created_at,
		       COALESCE(sc.total, 0), COALESCE(tc.total, 0), COALESCE(ac.total, 0),
		       COALESCE(inv.outstanding, 0)::text
		FROM schools s
		LEFT JOIN subscription_plans p ON p.id=s.plan_id
		LEFT JOIN (SELECT school_id, COUNT(*) total FROM students GROUP BY school_id) sc ON sc.school_id=s.id
		LEFT JOIN (SELECT school_id, COUNT(*) total FROM teachers GROUP BY school_id) tc ON tc.school_id=s.id
		LEFT JOIN (SELECT school_id, COUNT(*) total FROM users WHERE role='admin' GROUP BY school_id) ac ON ac.school_id=s.id
		LEFT JOIN (
		    SELECT i.school_id, SUM(GREATEST(i.amount - COALESCE(pp.paid, 0), 0)) outstanding
		    FROM platform_invoices i
		    LEFT JOIN (
		        SELECT invoice_id, SUM(amount) paid FROM platform_payments
		        WHERE status='completed' AND invoice_id IS NOT NULL GROUP BY invoice_id
		    ) pp ON pp.invoice_id=i.id
		    WHERE i.status='pending'
		    GROUP BY i.school_id
		) inv ON inv.school_id=s.id
		ORDER BY s.created_at DESC`)
	if err != nil {
		http.Error(w, "could not load schools", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type schoolRow struct {
		ID                    uuid.UUID  `json:"id"`
		Name                  string     `json:"name"`
		Code                  string     `json:"code"`
		Level                 string     `json:"level"`
		Location              string     `json:"location"`
		Contact               string     `json:"contact"`
		Status                string     `json:"status"`
		PlanID                *uuid.UUID `json:"planId"`
		PlanName              string     `json:"planName"`
		PlanPrice             string     `json:"planPrice"`
		SubscriptionStatus    string     `json:"subscriptionStatus"`
		SubscriptionExpiresAt *string    `json:"subscriptionExpiresAt"`
		SetupCompleted        bool       `json:"setupCompleted"`
		CreatedAt             time.Time  `json:"createdAt"`
		Students              int        `json:"students"`
		Teachers              int        `json:"teachers"`
		Admins                int        `json:"admins"`
		Outstanding           string     `json:"outstandingBalance"`
	}
	list := make([]schoolRow, 0)
	for rows.Next() {
		var s schoolRow
		var planID uuid.NullUUID
		var expires sql.NullTime
		if err := rows.Scan(&s.ID, &s.Name, &s.Code, &s.Level, &s.Location, &s.Contact, &s.Status,
			&planID, &s.PlanName, &s.PlanPrice, &s.SubscriptionStatus, &expires, &s.SetupCompleted, &s.CreatedAt,
			&s.Students, &s.Teachers, &s.Admins, &s.Outstanding); err != nil {
			http.Error(w, "could not read schools", http.StatusInternalServerError)
			return
		}
		if planID.Valid {
			id := planID.UUID
			s.PlanID = &id
		}
		if expires.Valid {
			v := expires.Time.Format("2006-01-02")
			s.SubscriptionExpiresAt = &v
		}
		list = append(list, s)
	}
	writeJSON(w, list)
}

func seedSchoolDefaults(tx *sql.Tx, ctx context.Context, schoolID uuid.UUID) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO grading_scales(school_id, code, performance_level, min_score, max_score, points)
		VALUES
			($1, 'EE1', 'Exceeding Expectation', 90, 100, 8),
			($1, 'EE2', 'Exceeding Expectation', 75, 89, 7),
			($1, 'ME1', 'Meeting Expectation', 58, 74, 6),
			($1, 'ME2', 'Meeting Expectation', 41, 57, 5),
			($1, 'AE1', 'Approaching Expectation', 31, 40, 4),
			($1, 'AE2', 'Approaching Expectation', 21, 30, 3),
			($1, 'BE1', 'Below Expectation', 11, 20, 2),
			($1, 'BE2', 'Below Expectation', 0, 10, 1)
		ON CONFLICT DO NOTHING`, schoolID)
	return err
}

func (h *Apiconfig) SuperadminCreateSchool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name                  string `json:"name"`
		Code                  string `json:"code"`
		Level                 string `json:"level"`
		Location              string `json:"location"`
		Contact               string `json:"contact"`
		PlanID                string `json:"planId"`
		SubscriptionStatus    string `json:"subscriptionStatus"`
		SubscriptionExpiresAt string `json:"subscriptionExpiresAt"`
		AdminName             string `json:"adminName"`
		AdminPhone            string `json:"adminPhone"`
		AdminPassword         string `json:"adminPassword"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.ToLower(strings.TrimSpace(req.Code))
	if req.Name == "" || !schoolCodePattern.MatchString(req.Code) {
		http.Error(w, "a school name and a code of 2-31 lowercase letters, numbers or hyphens are required", http.StatusBadRequest)
		return
	}
	var planID uuid.NullUUID
	if strings.TrimSpace(req.PlanID) != "" {
		parsed, err := uuid.Parse(req.PlanID)
		if err != nil {
			http.Error(w, "invalid planId", http.StatusBadRequest)
			return
		}
		var planExists bool
		if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM subscription_plans WHERE id=$1)`, parsed).Scan(&planExists); err != nil || !planExists {
			http.Error(w, "subscription plan not found", http.StatusBadRequest)
			return
		}
		planID = uuid.NullUUID{UUID: parsed, Valid: true}
	}
	subStatus := strings.TrimSpace(req.SubscriptionStatus)
	if subStatus == "" {
		subStatus = "trial"
	}
	if subStatus != "trial" && subStatus != "active" && subStatus != "past_due" && subStatus != "cancelled" {
		http.Error(w, "invalid subscription status", http.StatusBadRequest)
		return
	}
	var expires any
	if strings.TrimSpace(req.SubscriptionExpiresAt) != "" {
		if _, err := time.Parse("2006-01-02", req.SubscriptionExpiresAt); err != nil {
			http.Error(w, "subscriptionExpiresAt must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		expires = req.SubscriptionExpiresAt
	}
	// New trials last one month by default.
	started := time.Now().Format("2006-01-02")
	if expires == nil && subStatus == "trial" {
		expires = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	}
	adminPassword := req.AdminPassword
	adminCreated := false
	if strings.TrimSpace(req.AdminName) != "" || strings.TrimSpace(req.AdminPhone) != "" {
		if strings.TrimSpace(req.AdminName) == "" || strings.TrimSpace(req.AdminPhone) == "" {
			http.Error(w, "adminName and adminPhone must be given together", http.StatusBadRequest)
			return
		}
		if adminPassword == "" {
			adminPassword = defaultStudentPassword()
		}
		if !auth.IsStrongPassword(adminPassword) {
			http.Error(w, "administrator password must be strong (8+ chars, upper, lower, number, symbol)", http.StatusBadRequest)
			return
		}
		adminCreated = true
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not create school", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var schoolID uuid.UUID
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO schools(name, code, level, location, contact, plan_id, subscription_status, subscription_started_at, subscription_expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		req.Name, req.Code, strings.TrimSpace(req.Level), strings.TrimSpace(req.Location), strings.TrimSpace(req.Contact),
		planID, subStatus, started, expires).Scan(&schoolID)
	if err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "a school with this code already exists", http.StatusConflict)
			return
		}
		http.Error(w, "could not create school", http.StatusInternalServerError)
		return
	}
	if err := seedSchoolDefaults(tx, r.Context(), schoolID); err != nil {
		http.Error(w, "could not seed grading scales", http.StatusInternalServerError)
		return
	}
	var adminID uuid.UUID
	if adminCreated {
		hash, err := hashPassword(adminPassword)
		if err != nil {
			http.Error(w, "could not create administrator", http.StatusInternalServerError)
			return
		}
		err = tx.QueryRowContext(r.Context(), `
			INSERT INTO users(name, phone_number, password_hash, role, school_id, active)
			VALUES($1,$2,$3,'admin',$4,TRUE) RETURNING id`,
			strings.TrimSpace(req.AdminName), strings.TrimSpace(req.AdminPhone), hash, schoolID).Scan(&adminID)
		if err != nil {
			if isUniqueViolation(err) {
				http.Error(w, "administrator phone number is already registered in this school", http.StatusConflict)
				return
			}
			http.Error(w, "could not create administrator", http.StatusInternalServerError)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password) VALUES($1,TRUE)`, adminID); err != nil {
			http.Error(w, "could not prepare administrator account", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not create school", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "school.create", "school", schoolID.String(), map[string]any{"name": req.Name, "code": req.Code, "adminCreated": adminCreated})
	response := map[string]any{
		"id": schoolID, "name": req.Name, "code": req.Code,
		"message": "School created",
	}
	if adminCreated {
		response["admin"] = map[string]any{
			"id": adminID, "name": strings.TrimSpace(req.AdminName), "phoneNumber": strings.TrimSpace(req.AdminPhone),
			"defaultPassword": adminPassword,
		}
	}
	writeJSONStatus(w, http.StatusCreated, response)
}

func (h *Apiconfig) SuperadminUpdateSchool(w http.ResponseWriter, r *http.Request) {
	schoolID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid school id", http.StatusBadRequest)
		return
	}
	var req struct {
		Name                  string `json:"name"`
		Level                 string `json:"level"`
		Location              string `json:"location"`
		Contact               string `json:"contact"`
		PlanID                string `json:"planId"`
		SubscriptionStatus    string `json:"subscriptionStatus"`
		SubscriptionExpiresAt string `json:"subscriptionExpiresAt"`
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
	var planID uuid.NullUUID
	if strings.TrimSpace(req.PlanID) != "" {
		parsed, err := uuid.Parse(req.PlanID)
		if err != nil {
			http.Error(w, "invalid planId", http.StatusBadRequest)
			return
		}
		planID = uuid.NullUUID{UUID: parsed, Valid: true}
	}
	subStatus := strings.TrimSpace(req.SubscriptionStatus)
	if subStatus == "" {
		subStatus = "trial"
	}
	if subStatus != "trial" && subStatus != "active" && subStatus != "past_due" && subStatus != "cancelled" {
		http.Error(w, "invalid subscription status", http.StatusBadRequest)
		return
	}
	var expires any
	if strings.TrimSpace(req.SubscriptionExpiresAt) != "" {
		if _, err := time.Parse("2006-01-02", req.SubscriptionExpiresAt); err != nil {
			http.Error(w, "subscriptionExpiresAt must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		expires = req.SubscriptionExpiresAt
	}
	result, err := h.DBConn.ExecContext(r.Context(), `
		UPDATE schools SET name=$2, level=$3, location=$4, contact=$5, plan_id=$6,
		       subscription_status=$7, subscription_expires_at=$8, updated_at=NOW()
		WHERE id=$1`,
		schoolID, req.Name, strings.TrimSpace(req.Level), strings.TrimSpace(req.Location), strings.TrimSpace(req.Contact),
		planID, subStatus, expires)
	if err != nil {
		http.Error(w, "could not update school", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "school not found", http.StatusNotFound)
		return
	}
	h.audit(r, uuid.Nil, "school.update", "school", schoolID.String(), map[string]any{"name": req.Name})
	writeJSON(w, map[string]any{"message": "School updated"})
}

func (h *Apiconfig) SuperadminSchoolStatus(w http.ResponseWriter, r *http.Request) {
	schoolID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid school id", http.StatusBadRequest)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Status != "active" && req.Status != "suspended" {
		http.Error(w, "status must be active or suspended", http.StatusBadRequest)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `UPDATE schools SET status=$2, updated_at=NOW() WHERE id=$1`, schoolID, req.Status)
	if err != nil {
		http.Error(w, "could not update school status", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "school not found", http.StatusNotFound)
		return
	}
	h.audit(r, uuid.Nil, "school.status", "school", schoolID.String(), map[string]any{"status": req.Status})
	writeJSON(w, map[string]any{"id": schoolID, "status": req.Status})
}

func (h *Apiconfig) SuperadminCreateSchoolAdmin(w http.ResponseWriter, r *http.Request) {
	schoolID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid school id", http.StatusBadRequest)
		return
	}
	var req struct {
		Name        string `json:"name"`
		PhoneNumber string `json:"phoneNumber"`
		Password    string `json:"password"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	if req.Name == "" || req.PhoneNumber == "" {
		http.Error(w, "name and phoneNumber are required", http.StatusBadRequest)
		return
	}
	password := req.Password
	if password == "" {
		password = defaultStudentPassword()
	}
	if !auth.IsStrongPassword(password) {
		http.Error(w, "password must be strong (8+ chars, upper, lower, number, symbol)", http.StatusBadRequest)
		return
	}
	var schoolExists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM schools WHERE id=$1)`, schoolID).Scan(&schoolExists); err != nil || !schoolExists {
		http.Error(w, "school not found", http.StatusNotFound)
		return
	}
	hash, err := hashPassword(password)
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
	var adminID uuid.UUID
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO users(name, phone_number, password_hash, role, school_id, active)
		VALUES($1,$2,$3,'admin',$4,TRUE) RETURNING id`,
		req.Name, req.PhoneNumber, hash, schoolID).Scan(&adminID)
	if err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "phone number is already registered in this school", http.StatusConflict)
			return
		}
		http.Error(w, "could not create administrator", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password) VALUES($1,TRUE) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, adminID); err != nil {
		http.Error(w, "could not prepare administrator account", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not create administrator", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "school.admin.create", "user", adminID.String(), map[string]any{"schoolId": schoolID.String(), "phoneNumber": req.PhoneNumber})
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"id": adminID, "name": req.Name, "phoneNumber": req.PhoneNumber,
		"schoolId": schoolID, "defaultPassword": password,
	})
}

// ---------- School administrators ----------

func (h *Apiconfig) SuperadminListAdmins(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT u.id, u.name, COALESCE(u.phone_number, ''), u.active, u.school_id, s.name, u.created_at
		FROM users u JOIN schools s ON s.id=u.school_id
		WHERE u.role='admin' ORDER BY s.name, u.name`)
	if err != nil {
		http.Error(w, "could not load administrators", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type adminRow struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		PhoneNumber string    `json:"phoneNumber"`
		Active      bool      `json:"active"`
		SchoolID    uuid.UUID `json:"schoolId"`
		SchoolName  string    `json:"schoolName"`
		CreatedAt   time.Time `json:"createdAt"`
	}
	list := make([]adminRow, 0)
	for rows.Next() {
		var a adminRow
		if err := rows.Scan(&a.ID, &a.Name, &a.PhoneNumber, &a.Active, &a.SchoolID, &a.SchoolName, &a.CreatedAt); err != nil {
			http.Error(w, "could not read administrators", http.StatusInternalServerError)
			return
		}
		list = append(list, a)
	}
	writeJSON(w, list)
}

func (h *Apiconfig) SuperadminAdminStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid admin id", http.StatusBadRequest)
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `UPDATE users SET active=$2 WHERE id=$1 AND role='admin'`, id, req.Active)
	if err != nil {
		http.Error(w, "could not update administrator", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "school administrator not found", http.StatusNotFound)
		return
	}
	h.audit(r, uuid.Nil, "school.admin.status", "user", id.String(), map[string]any{"active": req.Active})
	writeJSON(w, map[string]any{"id": id, "active": req.Active})
}

func (h *Apiconfig) SuperadminResetAdminPassword(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid admin id", http.StatusBadRequest)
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
	result, err := tx.ExecContext(r.Context(), `UPDATE users SET password_hash=$2 WHERE id=$1 AND role='admin'`, id, hash)
	if err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "school administrator not found", http.StatusNotFound)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password,updated_at) VALUES($1,TRUE,NOW()) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, id); err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "school.admin.password_reset", "user", id.String(), nil)
	writeJSON(w, map[string]string{"message": "Password reset", "defaultPassword": password})
}

// ---------- Subscription plans ----------

type planJSON struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Price        string    `json:"price"`
	BillingCycle string    `json:"billingCycle"`
	Active       bool      `json:"active"`
}

func isValidPlanPrice(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || (len(parts) == 2 && len(parts[1]) > 2) {
		return false
	}
	for _, part := range parts {
		if part == "" && len(parts) == 1 {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func (h *Apiconfig) SuperadminListPlans(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT id, name, description, price::text, billing_cycle, active
		FROM subscription_plans ORDER BY price, name`)
	if err != nil {
		http.Error(w, "could not load plans", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	plans := make([]planJSON, 0)
	for rows.Next() {
		var p planJSON
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.BillingCycle, &p.Active); err != nil {
			http.Error(w, "could not read plans", http.StatusInternalServerError)
			return
		}
		plans = append(plans, p)
	}
	writeJSON(w, plans)
}

func (h *Apiconfig) SuperadminSavePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		Price        string `json:"price"`
		BillingCycle string `json:"billingCycle"`
		Active       *bool  `json:"active"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Price = strings.TrimSpace(req.Price)
	if req.Name == "" || !isValidPlanPrice(req.Price) {
		http.Error(w, "name and a non-negative price with up to 2 decimals are required", http.StatusBadRequest)
		return
	}
	if req.BillingCycle == "" {
		req.BillingCycle = "monthly"
	}
	switch req.BillingCycle {
	case "monthly", "termly", "yearly", "one_time":
	default:
		http.Error(w, "invalid billing cycle", http.StatusBadRequest)
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	var plan planJSON
	var err error
	if r.PathValue("id") == "" {
		err = h.DBConn.QueryRowContext(r.Context(), `
			INSERT INTO subscription_plans(name, description, price, billing_cycle, active)
			VALUES($1,$2,$3,$4,$5) RETURNING id, name, description, price::text, billing_cycle, active`,
			req.Name, strings.TrimSpace(req.Description), req.Price, req.BillingCycle, active).
			Scan(&plan.ID, &plan.Name, &plan.Description, &plan.Price, &plan.BillingCycle, &plan.Active)
	} else {
		id, parseErr := uuid.Parse(r.PathValue("id"))
		if parseErr != nil {
			http.Error(w, "invalid plan id", http.StatusBadRequest)
			return
		}
		err = h.DBConn.QueryRowContext(r.Context(), `
			UPDATE subscription_plans SET name=$2, description=$3, price=$4, billing_cycle=$5, active=$6
			WHERE id=$1 RETURNING id, name, description, price::text, billing_cycle, active`,
			id, req.Name, strings.TrimSpace(req.Description), req.Price, req.BillingCycle, active).
			Scan(&plan.ID, &plan.Name, &plan.Description, &plan.Price, &plan.BillingCycle, &plan.Active)
	}
	if err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "a plan with this name already exists", http.StatusConflict)
			return
		}
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "plan not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not save plan", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "plan.save", "subscription_plan", plan.ID.String(), map[string]any{"name": plan.Name, "price": plan.Price})
	writeJSON(w, plan)
}

func (h *Apiconfig) SuperadminDeletePlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid plan id", http.StatusBadRequest)
		return
	}
	var inUse bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM schools WHERE plan_id=$1)`, id).Scan(&inUse); err != nil {
		http.Error(w, "could not check plan usage", http.StatusInternalServerError)
		return
	}
	if inUse {
		http.Error(w, "this plan is assigned to a school; deactivate it instead", http.StatusConflict)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `DELETE FROM subscription_plans WHERE id=$1`, id)
	if err != nil {
		http.Error(w, "could not delete plan", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "plan not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Platform invoices & payments ----------

func (h *Apiconfig) SuperadminListInvoices(w http.ResponseWriter, r *http.Request) {
	filterSchool := strings.TrimSpace(r.URL.Query().Get("schoolId"))
	query := `
		SELECT i.id, i.school_id, s.name, COALESCE(p.name, ''), i.description, i.amount::text, i.due_date, i.status, i.created_at,
		       COALESCE(paid.total, 0)::text,
		       (i.amount - COALESCE(paid.total, 0))::text
		FROM platform_invoices i
		JOIN schools s ON s.id=i.school_id
		LEFT JOIN subscription_plans p ON p.id=i.plan_id
		LEFT JOIN (
		    SELECT invoice_id, SUM(amount) total FROM platform_payments
		    WHERE status='completed' AND invoice_id IS NOT NULL GROUP BY invoice_id
		) paid ON paid.invoice_id=i.id
		WHERE ($1 = '' OR i.school_id::text = $1)
		ORDER BY i.created_at DESC`
	rows, err := h.DBConn.QueryContext(r.Context(), query, filterSchool)
	if err != nil {
		http.Error(w, "could not load invoices", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type invoiceRow struct {
		ID          uuid.UUID `json:"id"`
		SchoolID    uuid.UUID `json:"schoolId"`
		SchoolName  string    `json:"schoolName"`
		PlanName    string    `json:"planName"`
		Description string    `json:"description"`
		Amount      string    `json:"amount"`
		DueDate     *string   `json:"dueDate"`
		Status      string    `json:"status"`
		CreatedAt   time.Time `json:"createdAt"`
		AmountPaid  string    `json:"amountPaid"`
		Balance     string    `json:"balance"`
	}
	list := make([]invoiceRow, 0)
	for rows.Next() {
		var inv invoiceRow
		var due sql.NullTime
		if err := rows.Scan(&inv.ID, &inv.SchoolID, &inv.SchoolName, &inv.PlanName, &inv.Description, &inv.Amount, &due, &inv.Status, &inv.CreatedAt, &inv.AmountPaid, &inv.Balance); err != nil {
			http.Error(w, "could not read invoices", http.StatusInternalServerError)
			return
		}
		if due.Valid {
			v := due.Time.Format("2006-01-02")
			inv.DueDate = &v
		}
		list = append(list, inv)
	}
	writeJSON(w, list)
}

func (h *Apiconfig) SuperadminCreateInvoice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SchoolID    string `json:"schoolId"`
		PlanID      string `json:"planId"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
		DueDate     string `json:"dueDate"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	schoolID, err := uuid.Parse(req.SchoolID)
	if err != nil {
		http.Error(w, "invalid schoolId", http.StatusBadRequest)
		return
	}
	if !isValidPlanPrice(req.Amount) {
		http.Error(w, "amount must be a non-negative number", http.StatusBadRequest)
		return
	}
	var planID uuid.NullUUID
	if strings.TrimSpace(req.PlanID) != "" {
		parsed, err := uuid.Parse(req.PlanID)
		if err != nil {
			http.Error(w, "invalid planId", http.StatusBadRequest)
			return
		}
		planID = uuid.NullUUID{UUID: parsed, Valid: true}
	}
	var due any
	if strings.TrimSpace(req.DueDate) != "" {
		if _, err := time.Parse("2006-01-02", req.DueDate); err != nil {
			http.Error(w, "dueDate must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		due = req.DueDate
	}
	var exists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM schools WHERE id=$1)`, schoolID).Scan(&exists); err != nil || !exists {
		http.Error(w, "school not found", http.StatusNotFound)
		return
	}
	var id uuid.UUID
	err = h.DBConn.QueryRowContext(r.Context(), `
		INSERT INTO platform_invoices(school_id, plan_id, description, amount, due_date)
		VALUES($1,$2,$3,$4,$5) RETURNING id`,
		schoolID, planID, strings.TrimSpace(req.Description), strings.TrimSpace(req.Amount), due).Scan(&id)
	if err != nil {
		http.Error(w, "could not create invoice", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "platform.invoice.create", "platform_invoice", id.String(), map[string]any{"schoolId": schoolID.String(), "amount": req.Amount})
	writeJSONStatus(w, http.StatusCreated, map[string]any{"id": id, "message": "Invoice created"})
}

func (h *Apiconfig) SuperadminVoidInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid invoice id", http.StatusBadRequest)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `UPDATE platform_invoices SET status='void', updated_at=NOW() WHERE id=$1 AND status='pending'`, id)
	if err != nil {
		http.Error(w, "could not void invoice", http.StatusInternalServerError)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		http.Error(w, "pending invoice not found", http.StatusNotFound)
		return
	}
	h.audit(r, uuid.Nil, "platform.invoice.void", "platform_invoice", id.String(), nil)
	writeJSON(w, map[string]any{"id": id, "status": "void"})
}

func (h *Apiconfig) SuperadminListPlatformPayments(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT pp.id, pp.school_id, s.name, pp.invoice_id, pp.amount::text, pp.method, pp.reference, pp.status, pp.paid_at, pp.notes
		FROM platform_payments pp JOIN schools s ON s.id=pp.school_id
		ORDER BY pp.paid_at DESC LIMIT 500`)
	if err != nil {
		http.Error(w, "could not load payments", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type paymentRow struct {
		ID         uuid.UUID  `json:"id"`
		SchoolID   uuid.UUID  `json:"schoolId"`
		SchoolName string     `json:"schoolName"`
		InvoiceID  *uuid.UUID `json:"invoiceId"`
		Amount     string     `json:"amount"`
		Method     string     `json:"method"`
		Reference  string     `json:"reference"`
		Status     string     `json:"status"`
		PaidAt     time.Time  `json:"paidAt"`
		Notes      string     `json:"notes"`
	}
	list := make([]paymentRow, 0)
	for rows.Next() {
		var p paymentRow
		var invoiceID uuid.NullUUID
		if err := rows.Scan(&p.ID, &p.SchoolID, &p.SchoolName, &invoiceID, &p.Amount, &p.Method, &p.Reference, &p.Status, &p.PaidAt, &p.Notes); err != nil {
			http.Error(w, "could not read payments", http.StatusInternalServerError)
			return
		}
		if invoiceID.Valid {
			id := invoiceID.UUID
			p.InvoiceID = &id
		}
		list = append(list, p)
	}
	writeJSON(w, list)
}

func (h *Apiconfig) SuperadminRecordPlatformPayment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SchoolID  string `json:"schoolId"`
		InvoiceID string `json:"invoiceId"`
		Amount    string `json:"amount"`
		Method    string `json:"method"`
		Reference string `json:"reference"`
		PaidAt    string `json:"paidAt"`
		Notes     string `json:"notes"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	schoolID, err := uuid.Parse(req.SchoolID)
	if err != nil {
		http.Error(w, "invalid schoolId", http.StatusBadRequest)
		return
	}
	if !isValidPaymentAmount(req.Amount) {
		http.Error(w, "amount must be a positive number", http.StatusBadRequest)
		return
	}
	method := strings.ToLower(strings.TrimSpace(req.Method))
	if method == "" {
		method = "cash"
	}
	switch method {
	case "cash", "bank", "mpesa", "other":
	default:
		http.Error(w, "method must be cash, bank, mpesa or other", http.StatusBadRequest)
		return
	}
	var invoiceID uuid.NullUUID
	if strings.TrimSpace(req.InvoiceID) != "" {
		parsed, err := uuid.Parse(req.InvoiceID)
		if err != nil {
			http.Error(w, "invalid invoiceId", http.StatusBadRequest)
			return
		}
		var belongs bool
		if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform_invoices WHERE id=$1 AND school_id=$2)`, parsed, schoolID).Scan(&belongs); err != nil || !belongs {
			http.Error(w, "invoice not found for this school", http.StatusBadRequest)
			return
		}
		invoiceID = uuid.NullUUID{UUID: parsed, Valid: true}
	}
	paidAt := time.Now()
	if strings.TrimSpace(req.PaidAt) != "" {
		if parsed, err := time.Parse("2006-01-02", req.PaidAt); err == nil {
			paidAt = parsed
		} else {
			http.Error(w, "paidAt must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
	}
	var exists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM schools WHERE id=$1)`, schoolID).Scan(&exists); err != nil || !exists {
		http.Error(w, "school not found", http.StatusNotFound)
		return
	}
	if strings.TrimSpace(req.Reference) != "" {
		var duplicate bool
		if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform_payments WHERE school_id=$1 AND reference=$2 AND reference <> '')`, schoolID, strings.TrimSpace(req.Reference)).Scan(&duplicate); err != nil {
			http.Error(w, "could not check payment reference", http.StatusInternalServerError)
			return
		}
		if duplicate {
			http.Error(w, "this payment reference was already recorded", http.StatusConflict)
			return
		}
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not record payment", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var paymentID uuid.UUID
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO platform_payments(school_id, invoice_id, amount, method, reference, status, paid_at, notes)
		VALUES($1,$2,$3,$4,$5,'completed',$6,$7) RETURNING id`,
		schoolID, invoiceID, strings.TrimSpace(req.Amount), method, strings.TrimSpace(req.Reference), paidAt, strings.TrimSpace(req.Notes)).Scan(&paymentID)
	if err != nil {
		http.Error(w, "could not record payment", http.StatusInternalServerError)
		return
	}
	if invoiceID.Valid {
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE platform_invoices SET status = CASE
				WHEN amount <= (SELECT COALESCE(SUM(amount),0) FROM platform_payments WHERE invoice_id=$1 AND status='completed') THEN 'paid'
				ELSE status END,
				updated_at=NOW()
			WHERE id=$1`, invoiceID.UUID); err != nil {
			http.Error(w, "could not update invoice status", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not record payment", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "platform.payment.record", "platform_payment", paymentID.String(), map[string]any{
		"schoolId": schoolID.String(), "amount": req.Amount, "method": method,
	})
	writeJSONStatus(w, http.StatusCreated, map[string]any{"id": paymentID, "message": "Platform payment recorded"})
}

func (h *Apiconfig) SuperadminRevenue(w http.ResponseWriter, r *http.Request) {
	var totalRevenue, monthRevenue, outstanding, paidInvoices string
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT
			(SELECT COALESCE(SUM(amount),0)::text FROM platform_payments WHERE status='completed'),
			(SELECT COALESCE(SUM(amount),0)::text FROM platform_payments
			 WHERE status='completed' AND paid_at >= date_trunc('month', NOW())),
			(SELECT COALESCE(SUM(GREATEST(i.amount - COALESCE(p.paid,0),0)),0)::text
			 FROM platform_invoices i
			 LEFT JOIN (SELECT invoice_id, SUM(amount) paid FROM platform_payments
			            WHERE status='completed' AND invoice_id IS NOT NULL GROUP BY invoice_id) p
			   ON p.invoice_id=i.id
			 WHERE i.status='pending'),
			(SELECT COALESCE(SUM(amount),0)::text FROM platform_payments WHERE status='completed' AND NOW() - paid_at < INTERVAL '30 days')`).
		Scan(&totalRevenue, &monthRevenue, &outstanding, &paidInvoices)
	if err != nil {
		http.Error(w, "could not load revenue", http.StatusInternalServerError)
		return
	}
	monthlyRows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT to_char(date_trunc('month', paid_at), 'YYYY-MM') AS month, SUM(amount)::text
		FROM platform_payments WHERE status='completed'
		GROUP BY 1 ORDER BY 1 DESC LIMIT 12`)
	if err != nil {
		http.Error(w, "could not load monthly revenue", http.StatusInternalServerError)
		return
	}
	type monthRow struct {
		Month string `json:"month"`
		Total string `json:"total"`
	}
	months := make([]monthRow, 0)
	for monthlyRows.Next() {
		var m monthRow
		if err := monthlyRows.Scan(&m.Month, &m.Total); err != nil {
			monthlyRows.Close()
			http.Error(w, "could not read monthly revenue", http.StatusInternalServerError)
			return
		}
		months = append(months, m)
	}
	monthlyRows.Close()
	schoolRows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT s.id, s.name, s.code,
		       COALESCE(col.total, 0)::text,
		       COALESCE(out.outstanding, 0)::text
		FROM schools s
		LEFT JOIN (
		    SELECT school_id, SUM(amount) total FROM platform_payments
		    WHERE status='completed' GROUP BY school_id
		) col ON col.school_id=s.id
		LEFT JOIN (
		    SELECT i.school_id, SUM(GREATEST(i.amount - COALESCE(pp.paid, 0), 0)) outstanding
		    FROM platform_invoices i
		    LEFT JOIN (
		        SELECT invoice_id, SUM(amount) paid FROM platform_payments
		        WHERE status='completed' AND invoice_id IS NOT NULL GROUP BY invoice_id
		    ) pp ON pp.invoice_id=i.id
		    WHERE i.status='pending'
		    GROUP BY i.school_id
		) out ON out.school_id=s.id
		ORDER BY s.name`)
	if err != nil {
		http.Error(w, "could not load school revenue", http.StatusInternalServerError)
		return
	}
	type schoolRevenue struct {
		SchoolID    uuid.UUID `json:"schoolId"`
		SchoolName  string    `json:"schoolName"`
		Code        string    `json:"code"`
		Collected   string    `json:"collected"`
		Outstanding string    `json:"outstanding"`
	}
	bySchool := make([]schoolRevenue, 0)
	for schoolRows.Next() {
		var s schoolRevenue
		if err := schoolRows.Scan(&s.SchoolID, &s.SchoolName, &s.Code, &s.Collected, &s.Outstanding); err != nil {
			schoolRows.Close()
			http.Error(w, "could not read school revenue", http.StatusInternalServerError)
			return
		}
		bySchool = append(bySchool, s)
	}
	schoolRows.Close()
	writeJSON(w, map[string]any{
		"totalRevenue": totalRevenue, "currentMonthRevenue": monthRevenue,
		"last30DaysRevenue": paidInvoices, "outstandingBalance": outstanding,
		"monthly": months, "bySchool": bySchool,
	})
}

// ---------- Activity ----------

func (h *Apiconfig) SuperadminActivity(w http.ResponseWriter, r *http.Request) {
	filterSchool := strings.TrimSpace(r.URL.Query().Get("schoolId"))
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT a.id, a.school_id, COALESCE(s.name, ''), a.user_id, COALESCE(u.name, ''),
		       a.actor_role, a.action, a.entity_type, a.entity_id, a.details::text, a.ip, a.created_at
		FROM audit_logs a
		LEFT JOIN schools s ON s.id=a.school_id
		LEFT JOIN users u ON u.id=a.user_id
		WHERE ($1 = '' OR a.school_id::text = $1)
		ORDER BY a.created_at DESC LIMIT $2`, filterSchool, limit)
	if err != nil {
		http.Error(w, "could not load activity", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type activityRow struct {
		ID         int64           `json:"id"`
		SchoolID   *uuid.UUID      `json:"schoolId"`
		SchoolName string          `json:"schoolName"`
		UserID     *uuid.UUID      `json:"userId"`
		UserName   string          `json:"userName"`
		ActorRole  string          `json:"actorRole"`
		Action     string          `json:"action"`
		EntityType string          `json:"entityType"`
		EntityID   string          `json:"entityId"`
		Details    json.RawMessage `json:"details"`
		IP         string          `json:"ip"`
		CreatedAt  time.Time       `json:"createdAt"`
	}
	list := make([]activityRow, 0)
	for rows.Next() {
		var a activityRow
		var schoolID, uid uuid.NullUUID
		var details string
		if err := rows.Scan(&a.ID, &schoolID, &a.SchoolName, &uid, &a.UserName, &a.ActorRole, &a.Action, &a.EntityType, &a.EntityID, &details, &a.IP, &a.CreatedAt); err != nil {
			http.Error(w, "could not read activity", http.StatusInternalServerError)
			return
		}
		if schoolID.Valid {
			id := schoolID.UUID
			a.SchoolID = &id
		}
		if uid.Valid {
			id := uid.UUID
			a.UserID = &id
		}
		if details != "" {
			a.Details = json.RawMessage(details)
		} else {
			a.Details = json.RawMessage("{}")
		}
		list = append(list, a)
	}
	writeJSON(w, list)
}

// ---------- Platform M-Pesa settings ----------

func (h *Apiconfig) SuperadminGetMPesaSettings(w http.ResponseWriter, r *http.Request) {
	var baseURL, shortcode, passkey, consumerKey, consumerSecret, callbackURL, callbackToken, transactionType string
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT mpesa_base_url, mpesa_shortcode, mpesa_passkey, mpesa_consumer_key, mpesa_consumer_secret,
		       mpesa_callback_url, mpesa_callback_token, mpesa_transaction_type
		FROM platform_settings WHERE id=TRUE`).Scan(&baseURL, &shortcode, &passkey, &consumerKey, &consumerSecret, &callbackURL, &callbackToken, &transactionType)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "could not load M-Pesa settings", http.StatusInternalServerError)
		return
	}
	if baseURL == "" {
		baseURL = envValue("MPESA_BASE_URL", "https://sandbox.safaricom.co.ke")
	}
	if callbackURL == "" {
		callbackURL = os.Getenv("MPESA_CALLBACK_URL")
	}
	writeJSON(w, map[string]any{
		"baseUrl": baseURL, "shortcode": shortcode, "passkey": passkey,
		"consumerKey": consumerKey, "consumerSecret": consumerSecret,
		"callbackUrl": callbackURL, "callbackToken": callbackToken,
		"transactionType": transactionType,
		"configured":      shortcode != "" && passkey != "" && consumerKey != "" && consumerSecret != "" && callbackURL != "",
	})
}

func (h *Apiconfig) SuperadminSaveMPesaSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaseURL         string `json:"baseUrl"`
		Shortcode       string `json:"shortcode"`
		Passkey         string `json:"passkey"`
		ConsumerKey     string `json:"consumerKey"`
		ConsumerSecret  string `json:"consumerSecret"`
		CallbackURL     string `json:"callbackUrl"`
		CallbackToken   string `json:"callbackToken"`
		TransactionType string `json:"transactionType"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://sandbox.safaricom.co.ke"
	}
	if !strings.HasPrefix(baseURL, "https://") && !strings.HasPrefix(baseURL, "http://") {
		http.Error(w, "M-Pesa base URL must start with https://", http.StatusBadRequest)
		return
	}
	callbackURL := strings.TrimSpace(req.CallbackURL)
	if callbackURL != "" {
		parsed, err := url.Parse(callbackURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			http.Error(w, "callback URL must be a public HTTPS URL to the backend, for example https://example.com/payments/mpesa/callback", http.StatusBadRequest)
			return
		}
	}
	token := strings.TrimSpace(req.CallbackToken)
	if token == "" {
		token = strings.ReplaceAll(uuid.NewString(), "-", "")
	}
	txType := strings.TrimSpace(req.TransactionType)
	if txType == "" {
		txType = "CustomerPayBillOnline"
	}
	_, err := h.DBConn.ExecContext(r.Context(), `
		INSERT INTO platform_settings(id, mpesa_base_url, mpesa_shortcode, mpesa_passkey, mpesa_consumer_key,
		       mpesa_consumer_secret, mpesa_callback_url, mpesa_callback_token, mpesa_transaction_type, updated_at)
		VALUES(TRUE,$1,$2,$3,$4,$5,$6,$7,$8,NOW())
		ON CONFLICT (id) DO UPDATE SET
		       mpesa_base_url=EXCLUDED.mpesa_base_url, mpesa_shortcode=EXCLUDED.mpesa_shortcode,
		       mpesa_passkey=EXCLUDED.mpesa_passkey, mpesa_consumer_key=EXCLUDED.mpesa_consumer_key,
		       mpesa_consumer_secret=EXCLUDED.mpesa_consumer_secret, mpesa_callback_url=EXCLUDED.mpesa_callback_url,
		       mpesa_callback_token=EXCLUDED.mpesa_callback_token, mpesa_transaction_type=EXCLUDED.mpesa_transaction_type,
		       updated_at=NOW()`,
		baseURL, strings.TrimSpace(req.Shortcode), strings.TrimSpace(req.Passkey), strings.TrimSpace(req.ConsumerKey),
		strings.TrimSpace(req.ConsumerSecret), callbackURL, token, txType)
	if err != nil {
		http.Error(w, "could not save M-Pesa settings", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "platform.mpesa.update", "platform_settings", "mpesa", map[string]any{"shortcode": strings.TrimSpace(req.Shortcode)})
	h.SuperadminGetMPesaSettings(w, r)
}

// ---------- Platform Paystack settings ----------

func (h *Apiconfig) SuperadminGetPaystackSettings(w http.ResponseWriter, r *http.Request) {
	var publicKey, secretKey string
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT paystack_public_key, paystack_secret_key FROM platform_settings WHERE id=TRUE`).Scan(&publicKey, &secretKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "could not load Paystack settings", http.StatusInternalServerError)
		return
	}
	if strings.TrimSpace(publicKey) == "" {
		publicKey = strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY"))
	}
	if strings.TrimSpace(secretKey) == "" {
		secretKey = strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY"))
	}
	writeJSON(w, map[string]any{
		"publicKey": publicKey, "secretKey": secretKey,
		"configured": strings.TrimSpace(publicKey) != "" && strings.TrimSpace(secretKey) != "",
	})
}

func (h *Apiconfig) SuperadminSavePaystackSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicKey string `json:"publicKey"`
		SecretKey string `json:"secretKey"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	publicKey := strings.TrimSpace(req.PublicKey)
	secretKey := strings.TrimSpace(req.SecretKey)
	_, err := h.DBConn.ExecContext(r.Context(), `
		INSERT INTO platform_settings(id, paystack_public_key, paystack_secret_key, updated_at)
		VALUES(TRUE,$1,$2,NOW())
		ON CONFLICT (id) DO UPDATE SET
		       paystack_public_key=EXCLUDED.paystack_public_key,
		       paystack_secret_key=EXCLUDED.paystack_secret_key,
		       updated_at=NOW()`,
		publicKey, secretKey)
	if err != nil {
		http.Error(w, "could not save Paystack settings", http.StatusInternalServerError)
		return
	}
	h.audit(r, uuid.Nil, "platform.paystack.update", "platform_settings", "paystack", map[string]any{"hasPublicKey": publicKey != "", "hasSecretKey": secretKey != ""})
	h.SuperadminGetPaystackSettings(w, r)
}

// ---------- Backups ----------

func (h *Apiconfig) SuperadminListBackups(w http.ResponseWriter, r *http.Request) {
	h.pruneBackups(r.Context())
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT b.id, b.scope, b.school_id, COALESCE(s.name, ''), b.filename, b.size_bytes, b.status, b.error_message, b.created_at
		FROM backup_records b LEFT JOIN schools s ON s.id=b.school_id
		ORDER BY b.created_at DESC LIMIT 200`)
	if err != nil {
		http.Error(w, "could not load backups", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	list := make([]backupRecordJSON, 0)
	for rows.Next() {
		var rec backupRecordJSON
		var schoolID uuid.NullUUID
		if err := rows.Scan(&rec.ID, &rec.Scope, &schoolID, &rec.School, &rec.Filename, &rec.SizeBytes, &rec.Status, &rec.Error, &rec.CreatedAt); err != nil {
			http.Error(w, "could not read backups", http.StatusInternalServerError)
			return
		}
		if schoolID.Valid {
			id := schoolID.UUID
			rec.SchoolID = &id
		}
		list = append(list, rec)
	}
	writeJSON(w, list)
}

func (h *Apiconfig) SuperadminCreateBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope    string `json:"scope"`
		SchoolID string `json:"schoolId"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var id uuid.UUID
	var err error
	if req.Scope == "platform" {
		id, err = h.createPlatformBackup(ctx, userID(r))
	} else if req.Scope == "school" {
		schoolID, parseErr := uuid.Parse(req.SchoolID)
		if parseErr != nil {
			http.Error(w, "schoolId is required for a school backup", http.StatusBadRequest)
			return
		}
		id, _, err = h.createSchoolBackup(ctx, schoolID, userID(r))
	} else {
		http.Error(w, "scope must be platform or school", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "backup failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	rec, _, _ := h.readBackupRecord(ctx, id)
	h.audit(r, uuid.Nil, "backup.create", "backup", id.String(), map[string]any{"scope": req.Scope, "schoolId": req.SchoolID})
	writeJSONStatus(w, http.StatusCreated, rec)
}

func (h *Apiconfig) SuperadminDownloadBackup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid backup id", http.StatusBadRequest)
		return
	}
	rec, path, err := h.readBackupRecord(r.Context(), id)
	if err != nil {
		http.Error(w, "backup not found", http.StatusNotFound)
		return
	}
	if rec.Status != "completed" {
		http.Error(w, "backup failed and cannot be downloaded", http.StatusNotFound)
		return
	}
	h.audit(r, uuid.Nil, "backup.download", "backup", id.String(), nil)
	serveBackupFile(w, path, rec.Filename)
}

func (h *Apiconfig) SuperadminRestoreBackup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid backup id", http.StatusBadRequest)
		return
	}
	rec, path, err := h.readBackupRecord(r.Context(), id)
	if err != nil {
		http.Error(w, "backup not found", http.StatusNotFound)
		return
	}
	if rec.Status != "completed" {
		http.Error(w, "only completed backups can be restored", http.StatusBadRequest)
		return
	}
	if _, statErr := os.Stat(path); statErr != nil {
		http.Error(w, "backup file is missing from server storage", http.StatusNotFound)
		return
	}
	ctx := r.Context()
	if rec.Scope == "platform" {
		// End other database sessions so pg_restore can replace the schema.
		_, _ = h.DBConn.ExecContext(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()`)
		if err := restorePlatformBackup(ctx, path); err != nil {
			http.Error(w, "platform restore failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			http.Error(w, "could not read backup file", http.StatusInternalServerError)
			return
		}
		var data schoolBackup
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.UseNumber()
		if err := decoder.Decode(&data); err != nil {
			http.Error(w, "backup file is not valid JSON", http.StatusBadRequest)
			return
		}
		if rec.SchoolID == nil {
			http.Error(w, "backup is not linked to a school", http.StatusBadRequest)
			return
		}
		if err := h.restoreSchoolBackup(ctx, data, userID(r)); err != nil {
			http.Error(w, "school restore failed: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	h.audit(r, uuid.Nil, "backup.restore", "backup", id.String(), map[string]any{"scope": rec.Scope, "schoolId": rec.SchoolID})
	writeJSON(w, map[string]string{"message": "Backup restored successfully"})
}

// SuperadminRestoreBackupFile restores a backup from a file the superadmin
// downloaded earlier. A .dump file restores the whole platform. A .json file
// restores the school stored inside the file.
func (h *Apiconfig) SuperadminRestoreBackupFile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "could not read the uploaded file", http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "choose a backup file to restore", http.StatusBadRequest)
		return
	}
	defer file.Close()
	filename := strings.ToLower(filepath.Base(header.Filename))
	scope := strings.ToLower(strings.TrimSpace(r.FormValue("scope")))
	if scope == "" {
		switch {
		case strings.HasSuffix(filename, ".dump"):
			scope = "platform"
		case strings.HasSuffix(filename, ".json"):
			scope = "school"
		default:
			http.Error(w, "file must be a .dump or .json backup", http.StatusBadRequest)
			return
		}
	}
	ctx := r.Context()
	switch scope {
	case "platform":
		if !strings.HasSuffix(filename, ".dump") {
			http.Error(w, "choose a .dump file for a platform restore", http.StatusBadRequest)
			return
		}
		tmp, tmpErr := os.CreateTemp(backupDir(), "upload-*.dump")
		if tmpErr != nil {
			http.Error(w, "could not save the uploaded file", http.StatusInternalServerError)
			return
		}
		tmpPath := tmp.Name()
		defer os.Remove(tmpPath)
		_, copyErr := io.Copy(tmp, file)
		closeErr := tmp.Close()
		if copyErr != nil || closeErr != nil {
			http.Error(w, "could not save the uploaded file", http.StatusInternalServerError)
			return
		}
		// End other database sessions so pg_restore can replace the schema.
		_, _ = h.DBConn.ExecContext(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()`)
		if err := restorePlatformBackup(ctx, tmpPath); err != nil {
			http.Error(w, "platform restore failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
	case "school":
		if !strings.HasSuffix(filename, ".json") {
			http.Error(w, "choose a .json file for a school restore", http.StatusBadRequest)
			return
		}
		var data schoolBackup
		decoder := json.NewDecoder(file)
		decoder.UseNumber()
		if err := decoder.Decode(&data); err != nil {
			http.Error(w, "backup file is not valid JSON", http.StatusBadRequest)
			return
		}
		if err := h.restoreSchoolBackup(ctx, data, userID(r)); err != nil {
			http.Error(w, "school restore failed: "+err.Error(), http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "scope must be platform or school", http.StatusBadRequest)
		return
	}
	h.audit(r, uuid.Nil, "backup.restore_file", "backup", header.Filename, map[string]any{"scope": scope})
	writeJSON(w, map[string]string{"message": "Backup restored successfully"})
}

var _ = errors.New
