package handlers

import (
	"database/sql"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

type schoolPlatformInvoice struct {
	ID          uuid.UUID `json:"id"`
	SchoolID    uuid.UUID `json:"schoolId"`
	PlanName    string    `json:"planName"`
	Description string    `json:"description"`
	Amount      string    `json:"amount"`
	DueDate     *string   `json:"dueDate"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	AmountPaid  string    `json:"amountPaid"`
	Balance     string    `json:"balance"`
}

// AdminListPlatformInvoices lists the platform subscription invoices of the
// signed-in school administrator's own school.
func (h *Apiconfig) AdminListPlatformInvoices(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT i.id, i.school_id, COALESCE(p.name, ''), i.description, i.amount::text, i.due_date, i.status, i.created_at,
		       COALESCE((SELECT SUM(pp.amount) FROM platform_payments pp WHERE pp.invoice_id=i.id AND pp.status='completed'),0)::text,
		       (i.amount - COALESCE((SELECT SUM(pp.amount) FROM platform_payments pp WHERE pp.invoice_id=i.id AND pp.status='completed'),0))::text
		FROM platform_invoices i
		LEFT JOIN subscription_plans p ON p.id=i.plan_id
		WHERE i.school_id=$1
		ORDER BY i.created_at DESC LIMIT 100`, school)
	if err != nil {
		http.Error(w, "could not load invoices", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	list := make([]schoolPlatformInvoice, 0)
	for rows.Next() {
		var inv schoolPlatformInvoice
		var due sql.NullTime
		if err := rows.Scan(&inv.ID, &inv.SchoolID, &inv.PlanName, &inv.Description, &inv.Amount, &due, &inv.Status, &inv.CreatedAt, &inv.AmountPaid, &inv.Balance); err != nil {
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

// AdminPayPlatformInvoice starts an M-Pesa STK prompt so the school can pay a
// platform subscription invoice.
func (h *Apiconfig) AdminPayPlatformInvoice(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	invoiceID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid invoice id", http.StatusBadRequest)
		return
	}
	var req struct {
		Amount      string `json:"amount"`
		PhoneNumber string `json:"phoneNumber"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, status, err := h.startPlatformMPesaPayment(r.Context(), school, invoiceID, req.Amount, req.PhoneNumber)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	h.audit(r, school, "platform.invoice.pay.mpesa", "platform_invoice", invoiceID.String(), map[string]any{"amount": req.Amount})
	writeJSONStatus(w, status, result)
}

// AdminPayPlatformInvoicePaystack starts a Paystack checkout so the school can
// pay a platform subscription invoice with Paystack.
func (h *Apiconfig) AdminPayPlatformInvoicePaystack(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	invoiceID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid invoice id", http.StatusBadRequest)
		return
	}
	var req struct {
		Amount string `json:"amount"`
		Email  string `json:"email"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(req.Email)
	if !strings.Contains(email, "@") || strings.HasPrefix(email, "@") || strings.HasSuffix(email, "@") || strings.ContainsAny(email, " \t\r\n") {
		http.Error(w, "enter a valid email address for the Paystack receipt", http.StatusBadRequest)
		return
	}
	origin := strings.TrimRight(r.Header.Get("Origin"), "/")
	if !strings.HasPrefix(origin, "http://") && !strings.HasPrefix(origin, "https://") {
		origin = strings.TrimRight(os.Getenv("FRONTEND_URL"), "/")
	}
	if !strings.HasPrefix(origin, "http://") && !strings.HasPrefix(origin, "https://") {
		http.Error(w, "could not find the website address for the Paystack return page", http.StatusBadRequest)
		return
	}
	callbackURL := origin + "/?paystack=return"
	result, status, err := h.startPlatformPaystackPayment(r.Context(), school, invoiceID, req.Amount, email, callbackURL)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	h.audit(r, school, "platform.invoice.pay.paystack", "platform_invoice", invoiceID.String(), map[string]any{"amount": req.Amount})
	writeJSONStatus(w, status, result)
}

// AdminVerifyPaystackPayment confirms a Paystack payment after the payer
// returns from the Paystack checkout page.
func (h *Apiconfig) AdminVerifyPaystackPayment(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Reference string `json:"reference"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	reference := strings.TrimSpace(req.Reference)
	if reference == "" {
		http.Error(w, "reference is required", http.StatusBadRequest)
		return
	}
	result, status, err := h.verifyPlatformPaystackPayment(r.Context(), school, reference)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	h.audit(r, school, "platform.invoice.pay.paystack.verify", "platform_payment", reference, map[string]any{"status": "completed"})
	writeJSONStatus(w, status, result)
}
