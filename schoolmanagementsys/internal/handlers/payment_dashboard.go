package handlers

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/google/uuid"
)

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return containsAny(msg, "duplicate key", "SQLSTATE 23505", "unique constraint")
}

func isForeignKeyViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return containsAny(msg, "foreign key", "SQLSTATE 23503")
}

func containsAny(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if len(needle) > 0 && len(haystack) >= len(needle) {
			for i := 0; i+len(needle) <= len(haystack); i++ {
				if haystack[i:i+len(needle)] == needle {
					return true
				}
			}
		}
	}
	return false
}

func (h *Apiconfig) GetRecentPayments(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	fromDate := r.URL.Query().Get("from")
	toDate := r.URL.Query().Get("to")
	var from, to sql.NullString
	if fromDate != "" {
		if _, err := time.Parse("2006-01-02", fromDate); err != nil {
			http.Error(w, "from must be a valid date", http.StatusBadRequest)
			return
		}
		from = sql.NullString{String: fromDate, Valid: true}
	}
	if toDate != "" {
		if _, err := time.Parse("2006-01-02", toDate); err != nil {
			http.Error(w, "to must be a valid date", http.StatusBadRequest)
			return
		}
		to = sql.NullString{String: toDate, Valid: true}
	}
	if from.Valid && to.Valid && from.String > to.String {
		http.Error(w, "from date must be on or before to date", http.StatusBadRequest)
		return
	}
	type paymentRow struct {
		ID                   uuid.UUID `json:"id"`
		StudentName          string    `json:"studentName"`
		AdmissionNumber      string    `json:"admissionNumber"`
		Amount               string    `json:"amount"`
		Method               string    `json:"method"`
		Status               string    `json:"status"`
		TransactionReference string    `json:"transactionReference"`
		CreatedAt            time.Time `json:"createdAt"`
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT p.id, u.name, s.admission_number, p.amount::text,
		       p.method, p.status, COALESCE(p.transaction_reference, ''), p.created_at
		FROM payments p
		JOIN student_fee_accounts sfa ON sfa.id = p.student_fee_account_id
		JOIN students s ON s.id = sfa.student_id
		JOIN users u ON u.id = s.user_id
		WHERE p.school_id = $3
		  AND ($1::date IS NULL OR p.created_at >= $1::date)
		  AND ($2::date IS NULL OR p.created_at < $2::date + INTERVAL '1 day')
		  AND p.status = 'completed'
		ORDER BY p.created_at DESC
		LIMIT 50`, from, to, school)
	if err != nil {
		http.Error(w, "could not load recent payments", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	payments := make([]paymentRow, 0)
	for rows.Next() {
		var payment paymentRow
		if err := rows.Scan(&payment.ID, &payment.StudentName, &payment.AdmissionNumber, &payment.Amount, &payment.Method, &payment.Status, &payment.TransactionReference, &payment.CreatedAt); err != nil {
			http.Error(w, "could not read recent payments", http.StatusInternalServerError)
			return
		}
		payments = append(payments, payment)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not read recent payments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, payments)
}
