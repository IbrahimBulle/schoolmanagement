package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/google/uuid"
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
	school := schoolID(r)
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT ft.id, ft.class_id, c.name, ft.name, ft.active
		FROM fee_templates ft JOIN classes c ON c.id=ft.class_id
		WHERE ft.school_id=$1 ORDER BY c.name, ft.name`, school)
	if err != nil {
		http.Error(w, "failed to load fee templates", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := make([]feeTemplate, 0)
	for rows.Next() {
		var x feeTemplate
		if err := rows.Scan(&x.ID, &x.ClassID, &x.ClassName, &x.Name, &x.Active); err != nil {
			http.Error(w, "failed to read fee templates", http.StatusInternalServerError)
			return
		}
		out = append(out, x)
	}
	if rows.Err() != nil {
		http.Error(w, "failed to read fee templates", http.StatusInternalServerError)
		return
	}
	writeJSON(w, out)
}

func (h *Apiconfig) SaveFeeTemplate(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name    string    `json:"name"`
		ClassID uuid.UUID `json:"classId"`
		Active  *bool     `json:"active"`
	}
	if decodeBody(w, r, &req) != nil || strings.TrimSpace(req.Name) == "" || req.ClassID == uuid.Nil {
		http.Error(w, "name and classId are required", http.StatusBadRequest)
		return
	}
	var classOK bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1 AND school_id=$2)`, req.ClassID, school).Scan(&classOK); err != nil || !classOK {
		http.Error(w, "class not found in your school", http.StatusBadRequest)
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not save template", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if active {
		if _, err = tx.ExecContext(r.Context(), `UPDATE fee_templates SET active=FALSE, updated_at=NOW() WHERE class_id=$1 AND school_id=$2 AND active=TRUE`, req.ClassID, school); err != nil {
			http.Error(w, "could not activate template", http.StatusInternalServerError)
			return
		}
	}
	var id uuid.UUID
	if r.PathValue("id") == "" {
		err = tx.QueryRowContext(r.Context(), `INSERT INTO fee_templates(school_id,class_id,name,active) VALUES($1,$2,$3,$4) RETURNING id`, school, req.ClassID, strings.TrimSpace(req.Name), active).Scan(&id)
	} else {
		id, err = uuid.Parse(r.PathValue("id"))
		if err == nil {
			err = tx.QueryRowContext(r.Context(), `UPDATE fee_templates SET class_id=$3,name=$4,active=$5,updated_at=NOW() WHERE id=$1 AND school_id=$2 RETURNING id`, id, school, req.ClassID, strings.TrimSpace(req.Name), active).Scan(&id)
		}
	}
	if err != nil {
		http.Error(w, "failed to save template; the class must exist and only one template may be active per class", http.StatusBadRequest)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "failed to save template", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "fee_template.save", "fee_template", id.String(), map[string]any{"classId": req.ClassID.String(), "active": active})
	if active {
		if err := h.issueClassInvoicesForActiveTerm(r.Context(), school, req.ClassID); err != nil {
			log.Printf("template saved but class invoices could not be synchronized: class=%s: %v", req.ClassID, err)
			http.Error(w, "template saved but student invoices could not be updated", http.StatusInternalServerError)
			return
		}
	}
	h.getTemplateByID(w, r, id)
}

func (h *Apiconfig) getTemplateByID(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	var x feeTemplate
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT ft.id,ft.class_id,c.name,ft.name,ft.active
		FROM fee_templates ft JOIN classes c ON c.id=ft.class_id
		WHERE ft.id=$1 AND ft.school_id=$2`, id, schoolID(r)).Scan(&x.ID, &x.ClassID, &x.ClassName, &x.Name, &x.Active)
	if err != nil {
		http.Error(w, "template not found", http.StatusNotFound)
		return
	}
	writeJSON(w, x)
}

func (h *Apiconfig) GetFeeTemplateItems(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid template id", http.StatusBadRequest)
		return
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT id,fee_template_id,code,description,amount::text
		FROM fee_template_items WHERE fee_template_id=$1 AND school_id=$2
		ORDER BY created_at,id`, id, schoolID(r))
	if err != nil {
		http.Error(w, "failed to load template items", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := make([]feeTemplateItem, 0)
	for rows.Next() {
		var x feeTemplateItem
		if err := rows.Scan(&x.ID, &x.FeeTemplateID, &x.Code, &x.Description, &x.Amount); err != nil {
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
	school := schoolID(r)
	var req struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
	}
	if decodeBody(w, r, &req) != nil || strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Description) == "" {
		http.Error(w, "code, description and amount are required", http.StatusBadRequest)
		return
	}
	if !isValidPaymentAmount(req.Amount) && strings.TrimSpace(req.Amount) != "0" {
		// Zero amount items are allowed by the schema (amount >= 0).
		if f, err := parseNonNegative(req.Amount); err != nil || f < 0 {
			http.Error(w, "amount must be a non-negative number", http.StatusBadRequest)
			return
		}
	}
	if r.PathValue("id") == "" {
		templateID, err := uuid.Parse(r.PathValue("templateId"))
		if err != nil {
			http.Error(w, "invalid template id", http.StatusBadRequest)
			return
		}
		var x feeTemplateItem
		err = h.DBConn.QueryRowContext(r.Context(), `
			INSERT INTO fee_template_items(fee_template_id,school_id,code,description,amount)
			SELECT ft.id, ft.school_id, $3, $4, $5 FROM fee_templates ft WHERE ft.id=$1 AND ft.school_id=$2
			RETURNING id,fee_template_id,code,description,amount::text`,
			templateID, school, strings.TrimSpace(req.Code), strings.TrimSpace(req.Description), req.Amount).
			Scan(&x.ID, &x.FeeTemplateID, &x.Code, &x.Description, &x.Amount)
		if err != nil {
			http.Error(w, "failed to add fee item; the template must exist in your school and the code must be unique", http.StatusBadRequest)
			return
		}
		if err := h.issueTemplateInvoicesForActiveTerm(r.Context(), school, templateID); err != nil {
			log.Printf("fee item saved but student invoices could not be synchronized: template=%s: %v", templateID, err)
			http.Error(w, "fee item saved but student invoices could not be updated", http.StatusInternalServerError)
			return
		}
		writeJSONStatus(w, http.StatusCreated, x)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", http.StatusBadRequest)
		return
	}
	var x feeTemplateItem
	err = h.DBConn.QueryRowContext(r.Context(), `
		UPDATE fee_template_items SET code=$3,description=$4,amount=$5
		WHERE id=$1 AND school_id=$2
		RETURNING id,fee_template_id,code,description,amount::text`,
		id, school, strings.TrimSpace(req.Code), strings.TrimSpace(req.Description), req.Amount).
		Scan(&x.ID, &x.FeeTemplateID, &x.Code, &x.Description, &x.Amount)
	if err != nil {
		http.Error(w, "fee item not found or invalid", http.StatusNotFound)
		return
	}
	if err := h.issueTemplateInvoicesForActiveTerm(r.Context(), school, x.FeeTemplateID); err != nil {
		log.Printf("fee item updated but student invoices could not be synchronized: template=%s: %v", x.FeeTemplateID, err)
		http.Error(w, "fee item updated but student invoices could not be updated", http.StatusInternalServerError)
		return
	}
	writeJSON(w, x)
}

func (h *Apiconfig) DeleteFeeTemplateItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", http.StatusBadRequest)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `DELETE FROM fee_template_items WHERE id=$1 AND school_id=$2`, id, schoolID(r))
	if err != nil {
		http.Error(w, "failed to delete fee item", http.StatusInternalServerError)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		http.Error(w, "fee item not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// issueInvoiceTx creates a class/term account once and snapshots the currently active template items.
func issueInvoiceTx(ctx context.Context, tx *sql.Tx, schoolID, studentID, classID, termID uuid.UUID) (bool, error) {
	var templateID uuid.UUID
	var amountDue string
	err := tx.QueryRowContext(ctx, `
		SELECT ft.id, COALESCE(SUM(item.amount), 0)::text
		FROM fee_templates ft
		LEFT JOIN fee_template_items item ON item.fee_template_id=ft.id
		WHERE ft.class_id=$1 AND ft.school_id=$2 AND ft.active=TRUE
		GROUP BY ft.id`, classID, schoolID).Scan(&templateID, &amountDue)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var structureID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		INSERT INTO fee_structures(class_id,term_id,name,school_id)
		SELECT c.id,$2,c.name||' '||t.name||' Fees',c.school_id
		FROM classes c JOIN terms t ON t.id=$2 AND t.school_id=c.school_id
		WHERE c.id=$1 AND c.school_id=$3
		ON CONFLICT(class_id,term_id) DO UPDATE SET name=fee_structures.name
		RETURNING id`, classID, termID, schoolID).Scan(&structureID)
	if err != nil {
		return false, err
	}
	var accountID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		INSERT INTO student_fee_accounts AS existing(student_id,fee_structure_id,amount_due,school_id)
		VALUES($1,$2,$3,$4)
		ON CONFLICT(student_id,fee_structure_id) DO UPDATE SET amount_due=EXCLUDED.amount_due
		WHERE existing.amount_due=0
		  AND NOT EXISTS (SELECT 1 FROM student_fee_account_items line WHERE line.student_fee_account_id=existing.id AND line.code <> 'OPENING')
		  AND NOT EXISTS (SELECT 1 FROM payments payment WHERE payment.student_fee_account_id=existing.id)
		RETURNING id`, studentID, structureID, amountDue, schoolID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM student_fee_account_items WHERE student_fee_account_id=$1 AND code='OPENING' AND amount=0`, accountID); err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO student_fee_account_items(student_fee_account_id,school_id,code,description,amount,source_template_item_id)
		SELECT $1,i.school_id,i.code,i.description,i.amount,i.id
		FROM fee_template_items i WHERE i.fee_template_id=$2 AND i.school_id=$3`, accountID, templateID, schoolID)
	return err == nil, err
}

func (h *Apiconfig) issueTemplateInvoicesForActiveTerm(ctx context.Context, schoolID, templateID uuid.UUID) error {
	var classID uuid.UUID
	var active bool
	if err := h.DBConn.QueryRowContext(ctx, `SELECT class_id,active FROM fee_templates WHERE id=$1 AND school_id=$2`, templateID, schoolID).Scan(&classID, &active); err != nil {
		return err
	}
	if !active {
		return nil
	}
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE status='active' AND school_id=$1 ORDER BY start_date DESC LIMIT 1`, schoolID).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.issueClassInvoices(ctx, schoolID, classID, termID)
}

func (h *Apiconfig) issueClassInvoicesForActiveTerm(ctx context.Context, schoolID, classID uuid.UUID) error {
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE status='active' AND school_id=$1 ORDER BY start_date DESC LIMIT 1`, schoolID).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.issueClassInvoices(ctx, schoolID, classID, termID)
}

func (h *Apiconfig) issueClassInvoices(ctx context.Context, schoolID, classID, termID uuid.UUID) error {
	rows, err := h.DBConn.QueryContext(ctx, `SELECT id FROM students WHERE status='active' AND class_id=$1 AND school_id=$2`, classID, schoolID)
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
		if _, err := issueInvoiceTx(ctx, tx, schoolID, studentID, classID, termID); err != nil {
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
	school := schoolID(r)
	var termID uuid.UUID
	err := h.DBConn.QueryRowContext(r.Context(), `SELECT id FROM terms WHERE status='active' AND school_id=$1 ORDER BY start_date DESC LIMIT 1`, school).Scan(&termID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "there is no active academic term", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "could not find active term", http.StatusInternalServerError)
		return
	}
	created, err := h.issueTermInvoices(r.Context(), school, termID)
	if err != nil {
		log.Printf("issue active term invoices: %v", err)
		http.Error(w, "failed to issue invoices", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "fees.issue_invoices", "term", termID.String(), map[string]any{"created": created})
	writeJSON(w, map[string]int{"created": created})
}

func (h *Apiconfig) issueTermInvoices(ctx context.Context, schoolID, termID uuid.UUID) (int, error) {
	rows, err := h.DBConn.QueryContext(ctx, `SELECT id,class_id FROM students WHERE status='active' AND class_id IS NOT NULL AND school_id=$1`, schoolID)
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
		did, e := issueInvoiceTx(ctx, tx, schoolID, s.id, s.classID, termID)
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
	school := schoolID(r)
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	var exists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM students WHERE id=$1 AND school_id=$2)`, studentID, school).Scan(&exists); err != nil || !exists {
		http.Error(w, "student not found", http.StatusNotFound)
		return
	}
	type invoice struct {
		ID             uuid.UUID
		Number         string
		Term           string
		Class          string
		Due            string
		Discount       string
		DiscountReason string
		Paid           string
		Balance        string
		Items          []map[string]any `json:"items"`
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT sfa.id,
		       'INV-' || upper(substr(replace(sfa.id::text, '-', ''), 1, 10)),
		       t.name || ' ' || t.year, c.name, sfa.amount_due::text,
		       sfa.discount_amount::text, sfa.discount_reason,
		       COALESCE(SUM(p.amount) FILTER (WHERE p.status='completed'), 0)::text,
		       (sfa.amount_due - sfa.discount_amount - COALESCE(SUM(p.amount) FILTER (WHERE p.status='completed'), 0))::text
		FROM student_fee_accounts sfa
		JOIN fee_structures fs ON fs.id=sfa.fee_structure_id
		JOIN terms t ON t.id=fs.term_id
		JOIN classes c ON c.id=fs.class_id
		LEFT JOIN payments p ON p.student_fee_account_id=sfa.id
		WHERE sfa.student_id=$1 AND sfa.school_id=$2
		GROUP BY sfa.id, t.id, c.id
		ORDER BY t.year DESC, t.start_date DESC`, studentID, school)
	if err != nil {
		http.Error(w, "failed to load student invoices", http.StatusInternalServerError)
		return
	}
	invoices := make([]invoice, 0)
	for rows.Next() {
		var current invoice
		if err := rows.Scan(&current.ID, &current.Number, &current.Term, &current.Class, &current.Due, &current.Discount, &current.DiscountReason, &current.Paid, &current.Balance); err != nil {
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
	rows.Close()
	if len(invoices) == 0 {
		writeJSON(w, []map[string]any{})
		return
	}
	lineRows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT item.student_fee_account_id, item.id, item.code, item.description, item.amount::text
		FROM student_fee_account_items item
		JOIN student_fee_accounts account ON account.id=item.student_fee_account_id
		WHERE account.student_id=$1 AND account.school_id=$2
		ORDER BY item.created_at, item.id`, studentID, school)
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
	lineRows.Close()
	out := make([]map[string]any, 0, len(invoices))
	for _, current := range invoices {
		out = append(out, map[string]any{
			"id": current.ID, "invoiceNumber": current.Number, "termName": current.Term,
			"className": current.Class, "amountDue": current.Due,
			"discountAmount": current.Discount, "discountReason": current.DiscountReason,
			"amountPaid": current.Paid, "balance": current.Balance, "items": current.Items,
		})
	}
	writeJSON(w, out)
}

func (h *Apiconfig) RunTermBillingScheduler() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		h.runTermBillingForAllSchools(ctx)
		cancel()
		<-ticker.C
	}
}

func (h *Apiconfig) runTermBillingForAllSchools(ctx context.Context) {
	rows, err := h.DBConn.QueryContext(ctx, `SELECT id FROM schools WHERE status='active'`)
	if err != nil {
		log.Printf("term billing scheduler: %v", err)
		return
	}
	schools := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err == nil {
			schools = append(schools, id)
		}
	}
	rows.Close()
	for _, school := range schools {
		_, _ = h.DBConn.ExecContext(ctx, `UPDATE terms SET status='closed' WHERE school_id=$1 AND status='active' AND end_date<CURRENT_DATE`, school)
		_, _ = h.DBConn.ExecContext(ctx, `
			UPDATE terms SET status='active'
			WHERE id = (
				SELECT id FROM terms WHERE school_id=$1 AND status='upcoming' AND start_date<=CURRENT_DATE
				ORDER BY year, start_date LIMIT 1
			)
			AND NOT EXISTS (SELECT 1 FROM terms WHERE school_id=$1 AND status='active')`, school)
		var activeID uuid.UUID
		if err := h.DBConn.QueryRowContext(ctx, `SELECT id FROM terms WHERE school_id=$1 AND status='active' ORDER BY start_date DESC LIMIT 1`, school).Scan(&activeID); err == nil {
			if _, err := h.issueTermInvoices(ctx, school, activeID); err != nil {
				log.Printf("term billing scheduler school %s: %v", school, err)
			}
		}
	}
}

func (h *Apiconfig) ResetStudentPassword(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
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
	result, err := tx.ExecContext(r.Context(), `
		UPDATE users u SET password_hash=$3
		FROM students s WHERE s.id=$1 AND s.school_id=$2 AND s.user_id=u.id`, studentID, school, hash)
	if err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		http.Error(w, "student not found", http.StatusNotFound)
		return
	}
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO user_password_state(user_id,must_change_password,updated_at)
		SELECT user_id,TRUE,NOW() FROM students WHERE id=$1 AND school_id=$2
		ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, studentID, school)
	if err != nil {
		http.Error(w, "password reset but could not set change requirement", http.StatusInternalServerError)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "could not reset password", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "student.password_reset", "student", studentID.String(), nil)
	writeJSON(w, map[string]string{"message": "Password reset; student must change it at next sign-in", "defaultPassword": password})
}

func (h *Apiconfig) ChangeMyPassword(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == uuid.Nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if decodeBody(w, r, &req) != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if !auth.IsStrongPassword(req.NewPassword) {
		http.Error(w, "password must be at least 8 characters and contain uppercase, lowercase, number, and special character", http.StatusBadRequest)
		return
	}
	var hash string
	err := h.DBConn.QueryRowContext(r.Context(), `SELECT password_hash FROM users WHERE id=$1`, uid).Scan(&hash)
	if err != nil || !auth.ValidatePassword([]byte(hash), []byte(req.CurrentPassword)) {
		http.Error(w, "current password is incorrect", http.StatusUnauthorized)
		return
	}
	newHash, err := hashPassword(req.NewPassword)
	if err != nil {
		http.Error(w, "could not update password", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update password", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `UPDATE users SET password_hash=$2 WHERE id=$1`, uid, newHash); err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password,updated_at) VALUES($1,FALSE,NOW()) ON CONFLICT(user_id) DO UPDATE SET must_change_password=FALSE,updated_at=NOW()`, uid)
	}
	if err != nil {
		http.Error(w, "could not update password", http.StatusInternalServerError)
		return
	}
	if tx.Commit() != nil {
		http.Error(w, "could not update password", http.StatusInternalServerError)
		return
	}
	role := auth.Role(r)
	token, err := auth.CreateJWT(uid, role, false)
	if err != nil {
		http.Error(w, "password updated but session could not be refreshed", http.StatusInternalServerError)
		return
	}
	auth.SetSessionCookie(w, token)
	writeJSON(w, map[string]string{"message": "password updated"})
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

func parseNonNegative(value string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(strings.TrimSpace(value), "%f", &f)
	return f, err
}

var _ = os.Getenv
