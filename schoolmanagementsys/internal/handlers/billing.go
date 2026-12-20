package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type feeTemplate struct {
	ID        uuid.UUID `json:"id"`
	ClassID   uuid.UUID `json:"classId"`
	ClassName string    `json:"className"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
}
type feeTemplateItem struct {
	ID            uuid.UUID `json:"id"`
	FeeTemplateID uuid.UUID `json:"feeTemplateId"`
	Code          string    `json:"code"`
	Description   string    `json:"description"`
	Amount        string    `json:"amount"`
}

func (h *Apiconfig) GetFeeTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DBConn.QueryContext(r.Context(), `SELECT ft.id, ft.class_id, c.name, ft.name, ft.active FROM fee_templates ft JOIN classes c ON c.id=ft.class_id ORDER BY c.name, ft.name`)
	if err != nil {
		http.Error(w, "failed to load fee templates", 500)
		return
	}
	defer rows.Close()
	out := make([]feeTemplate, 0)
	for rows.Next() {
		var x feeTemplate
		if err := rows.Scan(&x.ID, &x.ClassID, &x.ClassName, &x.Name, &x.Active); err != nil {
			http.Error(w, "failed to read fee templates", 500)
			return
		}
		out = append(out, x)
	}
	if rows.Err() != nil {
		http.Error(w, "failed to read fee templates", 500)
		return
	}
	writeJSON(w, out)
}
func (h *Apiconfig) SaveFeeTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string    `json:"name"`
		ClassID uuid.UUID `json:"classId"`
		Active  *bool     `json:"active"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || strings.TrimSpace(req.Name) == "" || req.ClassID == uuid.Nil {
		http.Error(w, "name and classId are required", 400)
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not save template", 500)
		return
	}
	defer tx.Rollback()
	if active {
		if _, err = tx.ExecContext(r.Context(), `UPDATE fee_templates SET active=FALSE, updated_at=NOW() WHERE class_id=$1 AND active=TRUE`, req.ClassID); err != nil {
			http.Error(w, "could not activate template", 500)
			return
		}
	}
	var id uuid.UUID
	if r.PathValue("id") == "" {
		err = tx.QueryRowContext(r.Context(), `INSERT INTO fee_templates(class_id,name,active) VALUES($1,$2,$3) RETURNING id`, req.ClassID, strings.TrimSpace(req.Name), active).Scan(&id)
	} else {
		id, err = uuid.Parse(r.PathValue("id"))
		if err == nil {
			var classID uuid.UUID
			err = tx.QueryRowContext(r.Context(), `UPDATE fee_templates SET class_id=$2,name=$3,active=$4,updated_at=NOW() WHERE id=$1 RETURNING id`, id, req.ClassID, strings.TrimSpace(req.Name), active).Scan(&classID)
		}
	}
	if err != nil {
		http.Error(w, "failed to save template (class must exist and only one template may be active per class)", 400)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "failed to save template", 500)
		return
	}
	if active {
		if err := h.issueClassInvoicesForActiveTerm(r.Context(), req.ClassID); err != nil {
			log.Printf("template saved but class invoices could not be synchronized: class=%s: %v", req.ClassID, err)
			http.Error(w, "template saved but student invoices could not be updated", 500)
			return
		}
	}
	h.getTemplateByID(w, r, id)
}
func (h *Apiconfig) getTemplateByID(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	var x feeTemplate
	err := h.DBConn.QueryRowContext(r.Context(), `SELECT ft.id,ft.class_id,c.name,ft.name,ft.active FROM fee_templates ft JOIN classes c ON c.id=ft.class_id WHERE ft.id=$1`, id).Scan(&x.ID, &x.ClassID, &x.ClassName, &x.Name, &x.Active)
	if err != nil {
		http.Error(w, "template not found", 404)
		return
	}
	writeJSON(w, x)
}
func (h *Apiconfig) GetFeeTemplateItems(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid template id", 400)
		return
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `SELECT id,fee_template_id,code,description,amount::text FROM fee_template_items WHERE fee_template_id=$1 ORDER BY created_at,id`, id)
	if err != nil {
		http.Error(w, "failed to load template items", 500)
		return
	}
	defer rows.Close()
	out := make([]feeTemplateItem, 0)

	for rows.Next() {
		var x feeTemplateItem
		if err := rows.Scan(
			&x.ID,
			&x.FeeTemplateID,
			&x.Code,
			&x.Description,
			&x.Amount,
		); err != nil {
			http.Error(w, "failed to read template items", http.StatusInternalServerError)
			return
		}
		out = append(out, x)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read template items", http.StatusInternalServerError)
		return
	}

	writeJSON(w, out)

}
func (h *Apiconfig) SaveFeeTemplateItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Description) == "" {
		http.Error(w, "code, description and amount are required", 400)
		return
	}
	if r.PathValue("id") == "" {
		templateID, err := uuid.Parse(r.PathValue("templateId"))
		if err != nil {
			http.Error(w, "invalid template id", 400)
			return
		}
		var x feeTemplateItem
		err = h.DBConn.QueryRowContext(r.Context(), `INSERT INTO fee_template_items(fee_template_id,code,description,amount) VALUES($1,$2,$3,$4) RETURNING id,fee_template_id,code,description,amount::text`, templateID, strings.TrimSpace(req.Code), strings.TrimSpace(req.Description), req.Amount).Scan(&x.ID, &x.FeeTemplateID, &x.Code, &x.Description, &x.Amount)
		if err != nil {
			http.Error(w, "failed to add fee item; amount must be non-negative and code unique", 400)
			return
		}
		if err := h.issueTemplateInvoicesForActiveTerm(r.Context(), templateID); err != nil {
			log.Printf("fee item saved but student invoices could not be synchronized: template=%s: %v", templateID, err)
			http.Error(w, "fee item saved but student invoices could not be updated", 500)
			return
		}
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, x)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", 400)
		return
	}
	var x feeTemplateItem
	err = h.DBConn.QueryRowContext(r.Context(), `UPDATE fee_template_items SET code=$2,description=$3,amount=$4 WHERE id=$1 RETURNING id,fee_template_id,code,description,amount::text`, id, strings.TrimSpace(req.Code), strings.TrimSpace(req.Description), req.Amount).Scan(&x.ID, &x.FeeTemplateID, &x.Code, &x.Description, &x.Amount)
	if err != nil {
		http.Error(w, "failed to update fee item", 400)
		return
	}
	if err := h.issueTemplateInvoicesForActiveTerm(r.Context(), x.FeeTemplateID); err != nil {
		log.Printf("fee item updated but student invoices could not be synchronized: template=%s: %v", x.FeeTemplateID, err)
		http.Error(w, "fee item updated but student invoices could not be updated", 500)
		return
	}
	writeJSON(w, x)
}
func (h *Apiconfig) DeleteFeeTemplateItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", 400)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `DELETE FROM fee_template_items WHERE id=$1`, id)
	if err != nil {
		http.Error(w, "failed to delete fee item", 500)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		http.Error(w, "fee item not found", 404)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// issueInvoiceTx creates a class/term account once and snapshots the currently active template items.
func issueInvoiceTx(ctx context.Context, tx *sql.Tx, studentID, classID, termID uuid.UUID) (bool, error) {
	var templateID uuid.UUID
	var amountDue string
	err := tx.QueryRowContext(ctx, `
		SELECT ft.id, COALESCE(SUM(item.amount), 0)::text
		FROM fee_templates ft
		LEFT JOIN fee_template_items item ON item.fee_template_id=ft.id
		WHERE ft.class_id=$1 AND ft.active=TRUE
		GROUP BY ft.id`, classID).Scan(&templateID, &amountDue)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	var structureID uuid.UUID
	err = tx.QueryRowContext(ctx, `INSERT INTO fee_structures(class_id,term_id,name) SELECT c.id,$2,c.name||' '||t.name||' Fees' FROM classes c JOIN terms t ON t.id=$2 WHERE c.id=$1 ON CONFLICT(class_id,term_id) DO UPDATE SET name=fee_structures.name RETURNING id`, classID, termID).Scan(&structureID)
	if err != nil {
		return false, err
	}
	var accountID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		INSERT INTO student_fee_accounts AS existing(student_id,fee_structure_id,amount_due)
		VALUES($1,$2,$3)
		ON CONFLICT(student_id,fee_structure_id) DO UPDATE SET amount_due=EXCLUDED.amount_due
		WHERE existing.amount_due=0
		  AND NOT EXISTS (SELECT 1 FROM student_fee_account_items line WHERE line.student_fee_account_id=existing.id AND line.code <> 'OPENING')
		  AND NOT EXISTS (SELECT 1 FROM payments payment WHERE payment.student_fee_account_id=existing.id)
		RETURNING id`, studentID, structureID, amountDue).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM student_fee_account_items WHERE student_fee_account_id=$1 AND code='OPENING' AND amount=0`, accountID); err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO student_fee_account_items(student_fee_account_id,code,description,amount,source_template_item_id) SELECT $1,i.code,i.description,i.amount,i.id FROM fee_template_items i WHERE i.fee_template_id=$2`, accountID, templateID)
	return err == nil, err
}

func (h *Apiconfig) issueTemplateInvoicesForActiveTerm(ctx context.Context, templateID uuid.UUID) error {
	var classID uuid.UUID
	var active bool
	if err := h.DBConn.QueryRowContext(ctx, `SELECT class_id,active FROM fee_templates WHERE id=$1`, templateID).Scan(&classID, &active); err != nil {
		return err
	}
	if !active {
		return nil
	}
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE status='active' ORDER BY start_date DESC LIMIT 1`).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.issueClassInvoices(ctx, classID, termID)
}

func (h *Apiconfig) issueClassInvoicesForActiveTerm(ctx context.Context, classID uuid.UUID) error {
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE status='active' ORDER BY start_date DESC LIMIT 1`).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.issueClassInvoices(ctx, classID, termID)
}

func (h *Apiconfig) issueClassInvoices(ctx context.Context, classID, termID uuid.UUID) error {
	rows, err := h.DBConn.QueryContext(ctx, `SELECT id FROM students WHERE status='active' AND class_id=$1`, classID)
	if err != nil {
		return err
	}
	var studentIDs []uuid.UUID
	for rows.Next() {
		var studentID uuid.UUID
		if err := rows.Scan(&studentID); err != nil {
			rows.Close()
			return err
		}
		studentIDs = append(studentIDs, studentID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, studentID := range studentIDs {
		tx, err := h.DBConn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := issueInvoiceTx(ctx, tx, studentID, classID, termID); err != nil {
			tx.Rollback()
			return fmt.Errorf("student %s: %w", studentID, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("student %s: %w", studentID, err)
		}
	}
	return nil
}
func (h *Apiconfig) IssueActiveTermInvoices(w http.ResponseWriter, r *http.Request) {
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(r.Context(), `SELECT id FROM terms WHERE status='active' ORDER BY start_date DESC LIMIT 1`).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "there is no active academic term", 409)
		return
	}
	if err != nil {
		http.Error(w, "could not find active term", 500)
		return
	}
	created, err := h.issueTermInvoices(r.Context(), termID)
	if err != nil {
		log.Printf("issue active term invoices: %v", err)
		http.Error(w, fmt.Sprintf("failed to issue invoices: %v", err), 500)
		return
	}
	writeJSON(w, map[string]int{"created": created})
}
func (h *Apiconfig) issueTermInvoices(ctx context.Context, termID uuid.UUID) (int, error) {
	rows, err := h.DBConn.QueryContext(ctx, `SELECT id,class_id FROM students WHERE status='active' AND class_id IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	type student struct{ id, classID uuid.UUID }
	list := []student{}
	for rows.Next() {
		var s student
		if err = rows.Scan(&s.id, &s.classID); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, s)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	created := 0
	for _, s := range list {
		tx, e := h.DBConn.BeginTx(ctx, nil)
		if e != nil {
			return created, fmt.Errorf("student %s: %w", s.id, e)
		}
		did, e := issueInvoiceTx(ctx, tx, s.id, s.classID, termID)
		if e == nil {
			e = tx.Commit()
		} else {
			tx.Rollback()
		}
		if e != nil {
			return created, e
		}
		if did {
			created++
		}
	}
	return created, nil
}
func (h *Apiconfig) GetStudentInvoices(w http.ResponseWriter, r *http.Request) {
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", 400)
		return
	}
	type invoice struct {
		ID      uuid.UUID
		Number  string
		Term    string
		Class   string
		Due     string
		Paid    string
		Balance string
		Items   []map[string]any `json:"items"`
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT sfa.id,
		       'INV-' || upper(substr(replace(sfa.id::text, '-', ''), 1, 10)),
		       t.name || ' ' || t.year, c.name, sfa.amount_due::text,
		       COALESCE(SUM(p.amount) FILTER (WHERE p.status='completed'), 0)::text,
		       (sfa.amount_due - COALESCE(SUM(p.amount) FILTER (WHERE p.status='completed'), 0))::text
		FROM student_fee_accounts sfa
		JOIN fee_structures fs ON fs.id=sfa.fee_structure_id
		JOIN terms t ON t.id=fs.term_id
		JOIN classes c ON c.id=fs.class_id
		LEFT JOIN payments p ON p.student_fee_account_id=sfa.id
		WHERE sfa.student_id=$1
		GROUP BY sfa.id, t.id, c.id
		ORDER BY t.year DESC, t.start_date DESC`, studentID)
	if err != nil {
		http.Error(w, "failed to load student invoices", 500)
		return
	}
	invoices := make([]invoice, 0)
	for rows.Next() {
		var current invoice
		if err := rows.Scan(&current.ID, &current.Number, &current.Term, &current.Class, &current.Due, &current.Paid, &current.Balance); err != nil {
			rows.Close()
			http.Error(w, "failed to read invoices", http.StatusInternalServerError)
			return
		}
		current.Items = make([]map[string]any, 0)
		invoices = append(invoices, current)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "failed to read invoices", http.StatusInternalServerError)
		return
	}
	if err := rows.Close(); err != nil {
		http.Error(w, "failed to read invoices", http.StatusInternalServerError)
		return
	}
	if len(invoices) == 0 {
		writeJSON(w, []map[string]any{})
		return
	}
	lineRows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT item.student_fee_account_id, item.id, item.code, item.description, item.amount::text
		FROM student_fee_account_items item
		JOIN student_fee_accounts account ON account.id=item.student_fee_account_id
		WHERE account.student_id=$1
		ORDER BY item.created_at, item.id`, studentID)
	if err != nil {
		http.Error(w, "failed to load invoice lines", http.StatusInternalServerError)
		return
	}
	invoiceByID := make(map[uuid.UUID]int, len(invoices))
	for i := range invoices {
		invoiceByID[invoices[i].ID] = i
	}
	for lineRows.Next() {
		var accountID, itemID uuid.UUID
		var code, description, amount string
		if err := lineRows.Scan(&accountID, &itemID, &code, &description, &amount); err != nil {
			lineRows.Close()
			http.Error(w, "failed to read invoice lines", http.StatusInternalServerError)
			return
		}
		if invoiceIndex, ok := invoiceByID[accountID]; ok {
			invoices[invoiceIndex].Items = append(invoices[invoiceIndex].Items, map[string]any{
				"id": itemID, "code": code, "description": description, "amount": amount,
			})
		}
	}
	if err := lineRows.Err(); err != nil {
		lineRows.Close()
		http.Error(w, "failed to read invoice lines", http.StatusInternalServerError)
		return
	}
	if err := lineRows.Close(); err != nil {
		http.Error(w, "failed to read invoice lines", http.StatusInternalServerError)
		return
	}
	out := make([]map[string]any, 0, len(invoices))
	for _, current := range invoices {
		out = append(out, map[string]any{
			"id": current.ID, "invoiceNumber": current.Number, "termName": current.Term,
			"className": current.Class, "amountDue": current.Due, "amountPaid": current.Paid,
			"balance": current.Balance, "items": current.Items,
		})
	}
	writeJSON(w, out)
}
func (h *Apiconfig) issueNextTerm(ctx context.Context) error {
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE status='upcoming' ORDER BY year,start_date LIMIT 1`).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = h.issueTermInvoices(ctx, termID)
	return err
}
func (h *Apiconfig) RunTermBillingScheduler() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		result, err := h.DBConn.ExecContext(ctx, `UPDATE terms SET status='closed' WHERE status='active' AND end_date<CURRENT_DATE`)
		if err == nil {
			var changed int64
			changed, err = result.RowsAffected()
			if err == nil && changed > 0 {
				err = h.issueNextTerm(ctx)
			}
		}
		if err == nil {
			result, err = h.DBConn.ExecContext(ctx, `UPDATE terms SET status='active' WHERE id=(SELECT id FROM terms WHERE status='upcoming' AND start_date<=CURRENT_DATE ORDER BY year,start_date LIMIT 1) AND NOT EXISTS (SELECT 1 FROM terms WHERE status='active')`)
			if err == nil {
				var changed int64
				changed, err = result.RowsAffected()
				if err == nil && changed > 0 {
					var activeID uuid.UUID
					if err = h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE status='active' LIMIT 1`).Scan(&activeID); err == nil {
						_, err = h.issueTermInvoices(ctx, activeID)
					}
				}
			}
		}
		if err != nil {
			log.Printf("term billing scheduler: %v", err)
		}
		cancel()
		<-ticker.C
	}
}
func (h *Apiconfig) IssueNextTermInvoices(ctx context.Context) error { return h.issueNextTerm(ctx) }

func defaultStudentPassword() string {
	value := os.Getenv("DEFAULT_STUDENT_PASSWORD")
	if value == "" {
		return "Welcome@2026"
	}
	return value
}
func (h *Apiconfig) ResetStudentPassword(w http.ResponseWriter, r *http.Request) {
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", 400)
		return
	}
	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", 500)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "could not reset password", 500)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not reset password", 500)
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE users u SET password_hash=$2 FROM students s WHERE s.id=$1 AND s.user_id=u.id`, studentID, string(hash))
	if err != nil {
		http.Error(w, "could not reset password", 500)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		http.Error(w, "student not found", 404)
		return
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password,updated_at) SELECT user_id,TRUE,NOW() FROM students WHERE id=$1 ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, studentID)
	if err != nil {
		http.Error(w, "password reset but could not set change requirement", 500)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "could not reset password", 500)
		return
	}
	writeJSON(w, map[string]string{"message": "Password reset; student must change it at next sign-in", "defaultPassword": password})
}
func (h *Apiconfig) ChangeMyPassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", 401)
		return
	}
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if !auth.IsStrongPassword(req.NewPassword) {
		http.Error(w, "password must be at least 8 characters and contain uppercase, lowercase, number, and special character", 400)
		return
	}
	var hash string
	err := h.DBConn.QueryRowContext(r.Context(), `SELECT password_hash FROM users WHERE id=$1`, userID).Scan(&hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.CurrentPassword)) != nil {
		http.Error(w, "current password is incorrect", 401)
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "could not update password", 500)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update password", 500)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `UPDATE users SET password_hash=$2 WHERE id=$1`, userID, string(newHash)); err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password,updated_at) VALUES($1,FALSE,NOW()) ON CONFLICT(user_id) DO UPDATE SET must_change_password=FALSE,updated_at=NOW()`, userID)
	}
	if err != nil {
		http.Error(w, "could not update password", 500)
		return
	}
	if tx.Commit() != nil {
		http.Error(w, "could not update password", 500)
		return
	}
	role, _ := r.Context().Value(auth.UserRoleKey).(string)
	token, err := auth.CreateJWT(userID, role, false)
	if err != nil {
		http.Error(w, "password updated but session could not be refreshed", 500)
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
	writeJSON(w, map[string]string{"message": "password updated"})
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// RunPaymentExpiryScheduler closes abandoned checkouts after one hour. The
// payment row remains as an audit record, but it can no longer be mistaken
// for a successful payment or completed by a late callback.
func (h *Apiconfig) RunPaymentExpiryScheduler() {
	closeExpired := func() {
		result, err := h.DBConn.Exec(`UPDATE payments SET status='failed' WHERE status='pending' AND created_at <= NOW() - INTERVAL '1 hour'`)
		if err != nil {
			log.Printf("expire pending payments: %v", err)
			return
		}
		if count, _ := result.RowsAffected(); count > 0 {
			log.Printf("expired %d pending payment(s)", count)
		}
	}
	closeExpired()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		closeExpired()
	}
}
