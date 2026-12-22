package handlers

import (
	"database/sql"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateFeeStructure(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		ClassID uuid.UUID `json:"classId"`
		TermID  uuid.UUID `json:"termId"`
		Name    string    `json:"name"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ClassID == uuid.Nil || req.TermID == uuid.Nil {
		http.Error(w, "classId and termId are required", http.StatusBadRequest)
		return
	}
	structure, err := h.DB.CreateFeeStructure(r.Context(), database.CreateFeeStructureParams{
		ClassID:  req.ClassID,
		TermID:   req.TermID,
		SchoolID: school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "class or term not found in your school", http.StatusBadRequest)
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "a fee structure already exists for this class and term", http.StatusConflict)
			return
		}
		http.Error(w, "could not create fee structure", http.StatusBadRequest)
		return
	}
	h.audit(r, school, "fee_structure.create", "fee_structure", structure.ID.String(), map[string]any{"classId": req.ClassID.String(), "termId": req.TermID.String()})
	writeJSONStatus(w, http.StatusCreated, structure)
}

func (h *Apiconfig) GetFeeStructures(w http.ResponseWriter, r *http.Request) {
	feestructures, err := h.DB.GetFeeStructures(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "could not load fee structures", http.StatusInternalServerError)
		return
	}
	writeJSON(w, feestructures)
}

func (h *Apiconfig) GetFeeStructure(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure id", http.StatusBadRequest)
		return
	}
	feestructure, err := h.DB.GetFeeStructure(r.Context(), database.GetFeeStructureParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "fee structure not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not load fee structure", http.StatusInternalServerError)
		return
	}
	writeJSON(w, feestructure)
}

func (h *Apiconfig) GetClassFeeBalances(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	classID, err := uuid.Parse(r.PathValue("classId"))
	if err != nil {
		http.Error(w, "invalid class ID", http.StatusBadRequest)
		return
	}
	balances, err := h.DB.GetClassFeeBalances(r.Context(), database.GetClassFeeBalancesParams{ClassID: classID, SchoolID: school})
	if err != nil {
		log.Printf("GetClassFeeBalances failed: %v", err)
		http.Error(w, "failed to get class fee balances", http.StatusInternalServerError)
		return
	}
	writeJSON(w, balances)
}

func (h *Apiconfig) RecordAdminPayment(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		StudentFeeAccountID  string `json:"studentFeeAccountId"`
		Amount               string `json:"amount"`
		Method               string `json:"method"`
		TransactionReference string `json:"transactionReference"`
		PhoneNumber          string `json:"phoneNumber"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	accountID, err := uuid.Parse(req.StudentFeeAccountID)
	if err != nil {
		http.Error(w, "invalid student fee account ID", http.StatusBadRequest)
		return
	}
	amount := strings.TrimSpace(req.Amount)
	method := strings.ToLower(strings.TrimSpace(req.Method))
	if !isValidPaymentAmount(amount) {
		http.Error(w, "amount must be a positive valid number", http.StatusBadRequest)
		return
	}
	switch method {
	case "cash", "mpesa", "bank":
	default:
		http.Error(w, "method must be cash, mpesa, or bank", http.StatusBadRequest)
		return
	}
	var accountExists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM student_fee_accounts WHERE id=$1 AND school_id=$2)`, accountID, school).Scan(&accountExists); err != nil {
		http.Error(w, "could not verify fee account", http.StatusInternalServerError)
		return
	}
	if !accountExists {
		http.Error(w, "student fee account not found", http.StatusNotFound)
		return
	}
	if method == "mpesa" {
		result, status, err := h.startMPesaPayment(r.Context(), school, accountID, amount, req.PhoneNumber)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		writeJSONStatus(w, status, result)
		return
	}
	reference := strings.TrimSpace(req.TransactionReference)
	if reference != "" {
		var duplicate bool
		if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM payments WHERE school_id=$1 AND transaction_reference=$2)`, school, reference).Scan(&duplicate); err != nil {
			http.Error(w, "could not check transaction reference", http.StatusInternalServerError)
			return
		}
		if duplicate {
			http.Error(w, "this transaction reference was already recorded", http.StatusConflict)
			return
		}
	}
	payment, err := h.DB.RecordAdminPayment(r.Context(), database.RecordAdminPaymentParams{
		StudentFeeAccountID: accountID,
		Amount:              amount,
		Method:              method,
		TransactionReference: sql.NullString{
			String: reference,
			Valid:  reference != "",
		},
		PhoneNumber: sql.NullString{
			String: strings.TrimSpace(req.PhoneNumber),
			Valid:  strings.TrimSpace(req.PhoneNumber) != "",
		},
		SchoolID: school,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			http.Error(w, "this transaction reference was already recorded", http.StatusConflict)
			return
		}
		log.Printf("RecordAdminPayment failed: %v", err)
		http.Error(w, "failed to record payment", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "payment.record", "payment", payment.ID.String(), map[string]any{
		"accountId": accountID.String(), "amount": amount, "method": method,
	})
	writeJSONStatus(w, http.StatusCreated, payment)
}

func (h *Apiconfig) UpdateFeeStructure(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure id", http.StatusBadRequest)
		return
	}
	var req struct {
		ClassId uuid.UUID `json:"classId"`
		TermId  uuid.UUID `json:"termId"`
		Name    string    `json:"name"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructure, err := h.DB.UpdateFeeStructure(r.Context(), database.UpdateFeeStructureParams{
		ID:       id,
		ClassID:  req.ClassId,
		TermID:   req.TermId,
		Name:     req.Name,
		SchoolID: school,
	})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "fee structure not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not update fee structure", http.StatusBadRequest)
		return
	}
	writeJSON(w, feestructure)
}

func (h *Apiconfig) DeleteFeeStructure(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteFeeStructure(r.Context(), database.DeleteFeeStructureParams{ID: id, SchoolID: schoolID(r)}); err != nil {
		http.Error(w, "could not delete fee structure; it may have accounts linked to it", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Apiconfig) CreateFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure id", http.StatusBadRequest)
		return
	}
	var req struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Description = strings.TrimSpace(req.Description)
	if req.Code == "" || req.Description == "" {
		http.Error(w, "code and description are required", http.StatusBadRequest)
		return
	}
	item, err := h.DB.CreateFeeStructureItem(r.Context(), database.CreateFeeStructureItemParams{
		FeeStructureID: id,
		Code:           req.Code,
		Description:    req.Description,
		Amount:         strings.TrimSpace(req.Amount),
		SchoolID:       school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "fee structure not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not add fee item; amount must be non-negative and code unique", http.StatusBadRequest)
		return
	}
	writeJSONStatus(w, http.StatusCreated, item)
}

func (h *Apiconfig) GetFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", http.StatusBadRequest)
		return
	}
	item, err := h.DB.GetFeeStructureItem(r.Context(), database.GetFeeStructureItemParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "fee item not found", http.StatusNotFound)
		return
	}
	writeJSON(w, item)
}

func (h *Apiconfig) GetFeeStructureItems(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure id", http.StatusBadRequest)
		return
	}
	items, err := h.DB.GetFeeStructureItems(r.Context(), database.GetFeeStructureItemsParams{FeeStructureID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "could not load fee items", http.StatusInternalServerError)
		return
	}
	writeJSON(w, items)
}

func (h *Apiconfig) UpdateFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", http.StatusBadRequest)
		return
	}
	var req struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	item, err := h.DB.UpdateFeeStructureItem(r.Context(), database.UpdateFeeStructureItemParams{
		ID:          id,
		Code:        strings.TrimSpace(req.Code),
		Description: strings.TrimSpace(req.Description),
		Amount:      strings.TrimSpace(req.Amount),
		SchoolID:    schoolID(r),
	})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "fee item not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not update fee item", http.StatusBadRequest)
		return
	}
	writeJSON(w, item)
}

func (h *Apiconfig) DeleteFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid item id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteFeeStructureItem(r.Context(), database.DeleteFeeStructureItemParams{ID: id, SchoolID: schoolID(r)}); err != nil {
		http.Error(w, "could not delete fee item", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Apiconfig) CreateStudentFeeAccount(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		StudentID      uuid.UUID `json:"studentId"`
		FeeStructureID uuid.UUID `json:"feeStructureId"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.StudentID == uuid.Nil || req.FeeStructureID == uuid.Nil {
		http.Error(w, "studentId and feeStructureId are required", http.StatusBadRequest)
		return
	}
	account, err := h.DB.CreateStudentFeeAccount(r.Context(), database.CreateStudentFeeAccountParams{
		StudentID:      req.StudentID,
		FeeStructureID: req.FeeStructureID,
		SchoolID:       school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student or fee structure not found in your school", http.StatusBadRequest)
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "this student already has an account for that fee structure", http.StatusConflict)
			return
		}
		http.Error(w, "could not create student fee account", http.StatusBadRequest)
		return
	}
	writeJSONStatus(w, http.StatusCreated, account)
}

func (h *Apiconfig) CreateStudentFeeAccountsBulk(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		ClassId       uuid.UUID `json:"classId"`
		FeeStrucureId uuid.UUID `json:"feeStructureId"`
		AmountDue     string    `json:"amountDue"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	accounts, err := h.DB.CreateStudentFeeAccountsBulk(r.Context(), database.CreateStudentFeeAccountsBulkParams{
		FeeStructureID: req.FeeStrucureId,
		SchoolID:       school,
	})
	if err != nil {
		http.Error(w, "could not create student fee accounts", http.StatusBadRequest)
		return
	}
	writeJSONStatus(w, http.StatusCreated, accounts)
}

func (h *Apiconfig) GetStudentFeeAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee account id", http.StatusBadRequest)
		return
	}
	account, err := h.DB.GetStudentFeeAccount(r.Context(), database.GetStudentFeeAccountParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "student fee account not found", http.StatusNotFound)
		return
	}
	writeJSON(w, account)
}

func (h *Apiconfig) GetStudentFees(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	accounts, err := h.DB.GetStudentFees(r.Context(), database.GetStudentFeesParams{StudentID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "could not load student fees", http.StatusInternalServerError)
		return
	}
	writeJSON(w, accounts)
}

func (h *Apiconfig) UpdateStudentFeeAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee account id", http.StatusBadRequest)
		return
	}
	var req struct {
		AmountDue string `json:"amountDue"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	account, err := h.DB.UpdateStudentFeeAccount(r.Context(), database.UpdateStudentFeeAccountParams{
		ID:        id,
		AmountDue: strings.TrimSpace(req.AmountDue),
		SchoolID:  schoolID(r),
	})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "student fee account not found", http.StatusNotFound)
			return
		}
		http.Error(w, "amount must be a valid non-negative number", http.StatusBadRequest)
		return
	}
	writeJSON(w, account)
}

// SetStudentFeeAccountDiscount lets a school admin give a discount to one
// student fee account. The discount is deducted when balances are calculated.
func (h *Apiconfig) SetStudentFeeAccountDiscount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee account id", http.StatusBadRequest)
		return
	}
	var req struct {
		DiscountAmount string `json:"discountAmount"`
		Reason         string `json:"reason"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	discountText := strings.TrimSpace(req.DiscountAmount)
	discount, err := strconv.ParseFloat(discountText, 64)
	if err != nil || discount < 0 || math.IsNaN(discount) || math.IsInf(discount, 0) {
		http.Error(w, "discount must be a valid non-negative number", http.StatusBadRequest)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 200 {
		reason = reason[:200]
	}
	school := schoolID(r)
	var studentID uuid.UUID
	var amountDueText string
	err = h.DBConn.QueryRowContext(r.Context(), `SELECT student_id, amount_due::text FROM student_fee_accounts WHERE id=$1 AND school_id=$2`, id, school).Scan(&studentID, &amountDueText)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "student fee account not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not load student fee account", http.StatusInternalServerError)
		return
	}
	amountDue, _ := strconv.ParseFloat(amountDueText, 64)
	if discount > amountDue {
		http.Error(w, "discount cannot be more than the amount due", http.StatusBadRequest)
		return
	}
	discountValue := strconv.FormatFloat(discount, 'f', 2, 64)
	var updatedAmountDue, updatedDiscount, updatedReason string
	err = h.DBConn.QueryRowContext(r.Context(), `
		UPDATE student_fee_accounts
		SET discount_amount=$3, discount_reason=$4
		WHERE id=$1 AND school_id=$2
		RETURNING amount_due::text, discount_amount::text, discount_reason`,
		id, school, discountValue, reason).Scan(&updatedAmountDue, &updatedDiscount, &updatedReason)
	if err != nil {
		http.Error(w, "could not save the discount", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "fee_account.discount", "student_fee_account", id.String(), map[string]any{
		"studentId": studentID.String(), "discountAmount": updatedDiscount, "reason": updatedReason,
	})
	writeJSON(w, map[string]any{
		"id": id, "studentId": studentID, "amountDue": updatedAmountDue,
		"discountAmount": updatedDiscount, "discountReason": updatedReason,
		"message": "Discount saved",
	})
}

func (h *Apiconfig) CreatePayment(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		StudentFeeAccountId uuid.UUID `json:"studentFeeAccountId"`
		Amount              string    `json:"amount"`
		Method              string    `json:"method"`
		TransactionRef      string    `json:"transactionRef"`
		PhoneNumber         string    `json:"phoneNumber"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !isValidPaymentAmount(req.Amount) {
		http.Error(w, "amount must be a positive valid number", http.StatusBadRequest)
		return
	}
	if req.Method != "mpesa" && req.Method != "cash" && req.Method != "bank" {
		http.Error(w, "invalid payment method", http.StatusBadRequest)
		return
	}
	var accountExists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM student_fee_accounts WHERE id=$1 AND school_id=$2)`, req.StudentFeeAccountId, school).Scan(&accountExists); err != nil || !accountExists {
		http.Error(w, "student fee account not found", http.StatusNotFound)
		return
	}
	payment, err := h.DB.CreatePayment(r.Context(), database.CreatePaymentParams{
		StudentFeeAccountID:  req.StudentFeeAccountId,
		Amount:               req.Amount,
		Method:               req.Method,
		TransactionReference: sql.NullString{String: strings.TrimSpace(req.TransactionRef), Valid: strings.TrimSpace(req.TransactionRef) != ""},
		PhoneNumber:          sql.NullString{String: strings.TrimSpace(req.PhoneNumber), Valid: strings.TrimSpace(req.PhoneNumber) != ""},
		SchoolID:             school,
	})
	if err != nil {
		http.Error(w, "could not create payment; reference may already exist", http.StatusBadRequest)
		return
	}
	writeJSONStatus(w, http.StatusCreated, payment)
}

func (h *Apiconfig) GetPayment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid payment id", http.StatusBadRequest)
		return
	}
	payment, err := h.DB.GetPayment(r.Context(), database.GetPaymentParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "payment not found", http.StatusNotFound)
		return
	}
	writeJSON(w, payment)
}

func (h *Apiconfig) GetStudentPayments(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	payments, err := h.DB.GetStudentPayments(r.Context(), database.GetStudentPaymentsParams{StudentID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "could not load payments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, payments)
}

func (h *Apiconfig) UpdatePaymentStatus(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid payment id", http.StatusBadRequest)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch req.Status {
	case "pending", "completed", "failed", "cancelled":
	default:
		http.Error(w, "invalid payment status", http.StatusBadRequest)
		return
	}
	payment, err := h.DB.UpdatePaymentStatus(r.Context(), database.UpdatePaymentStatusParams{
		ID:       id,
		Status:   req.Status,
		SchoolID: school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "payment not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not update payment", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "payment.status", "payment", id.String(), map[string]any{"status": req.Status})
	writeJSON(w, payment)
}

func (h *Apiconfig) GetStudentFeeSummary(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	summary, err := h.DB.GetStudentFeeSummary(r.Context(), database.GetStudentFeeSummaryParams{StudentID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "could not load fee summary", http.StatusInternalServerError)
		return
	}
	writeJSON(w, summary)
}
