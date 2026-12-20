package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateFeeStructure(w http.ResponseWriter, r *http.Request) {
	type request struct {
		ClassID uuid.UUID `json:"classId"`
		TermID  uuid.UUID `json:"termId"`
		Name    string    `json:"name"`
	}

	var req request
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructure, err := h.DB.CreateFeeStructure(r.Context(), database.CreateFeeStructureParams{
		ClassID: req.ClassID,
		TermID:  req.TermID,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(feestructure)
}

func (h *Apiconfig) GetFeeStructures(w http.ResponseWriter, r *http.Request) {

	feestructures, err := h.DB.GetFeeStructures(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(feestructures)

}

// func(h *Apiconfig) GetClassFeeBalances(w http.ResponseWriter, r *http.Request){
// 	idstr:=r.PathValue("id")
// 	id,err:=uuid.Parse(idstr)
// 	if err!=nil{
// 		http.Error(w,err.Error(),http.StatusBadRequest)
// 		return
// 	}
// 	feeBalances,err:=h.DB.GetClassFeeBalances(r.Context(),id)
// 	if err!=nil{
// 		http.Error(w,err.Error(),http.StatusBadRequest)
// 		return
// 	}
// 	w.Header().Set("Content-Type","application/json")
// 	w.WriteHeader(http.StatusOK)
// 	json.NewEncoder(w).Encode(feeBalances)
// }

func (h *Apiconfig) GetFeeStructure(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructure, err := h.DB.GetFeeStructure(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(feestructure)

}

func (h *Apiconfig) GetClassFeeBalances(
	w http.ResponseWriter,
	r *http.Request,
) {
	classID, err := uuid.Parse(r.PathValue("classId"))
	if err != nil {
		http.Error(w, "Invalid class ID", http.StatusBadRequest)
		return
	}

	balances, err := h.DB.GetClassFeeBalances(
		r.Context(),
		classID,
	)
	if err != nil {
		log.Printf("GetClassFeeBalances failed: %v", err)
		http.Error(
			w,
			"Failed to get class fee balances",
			http.StatusInternalServerError,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(balances); err != nil {
		log.Printf("Encoding class fee balances failed: %v", err)
	}
}

func (h *Apiconfig) RecordAdminPayment(
	w http.ResponseWriter,
	r *http.Request,
) {
	var req struct {
		StudentFeeAccountID  string `json:"studentFeeAccountId"`
		Amount               string `json:"amount"`
		Method               string `json:"method"`
		TransactionReference string `json:"transactionReference"`
		PhoneNumber          string `json:"phoneNumber"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON request", http.StatusBadRequest)
		return
	}

	accountID, err := uuid.Parse(req.StudentFeeAccountID)
	if err != nil {
		http.Error(w, "Invalid student fee account ID", http.StatusBadRequest)
		return
	}

	amount := strings.TrimSpace(req.Amount)
	method := strings.ToLower(strings.TrimSpace(req.Method))

	// Validate amount as a positive decimal.
	if !isValidPaymentAmount(amount) {
		http.Error(w, "Amount must be a positive valid number", http.StatusBadRequest)
		return
	}

	switch method {
	case "cash", "mpesa", "bank":
		// Supported payment methods.
	default:
		http.Error(w, "Method must be cash, mpesa, or bank", http.StatusBadRequest)
		return
	}
	if method == "mpesa" {
		result, status, err := h.startMPesaPayment(r.Context(), accountID, amount, req.PhoneNumber)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(result)
		return
	}

	payment, err := h.DB.RecordAdminPayment(
		r.Context(),
		database.RecordAdminPaymentParams{
			StudentFeeAccountID: accountID,
			Amount:              amount,
			Method:              method,
			TransactionReference: sql.NullString{
				String: strings.TrimSpace(req.TransactionReference),
				Valid:  strings.TrimSpace(req.TransactionReference) != "",
			},
			PhoneNumber: sql.NullString{
				String: strings.TrimSpace(req.PhoneNumber),
				Valid:  strings.TrimSpace(req.PhoneNumber) != "",
			},
		},
	)
	if err != nil {
		log.Printf("RecordAdminPayment failed: %v", err)

		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Student fee account not found", http.StatusNotFound)
			return
		}

		http.Error(w, "Failed to record payment", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(payment); err != nil {
		log.Printf("Encoding payment response failed: %v", err)
	}
}
func (h *Apiconfig) UpdateFeeStructure(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type request struct {
		ClassId uuid.UUID `json:"classId"`
		TermId  uuid.UUID `json:"termId"`
		Name    string    `json:"name"`
	}
	var req request
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	feestructure, err := h.DB.UpdateFeeStructure(r.Context(), database.UpdateFeeStructureParams{
		ID:      id,
		ClassID: req.ClassId,
		TermID:  req.TermId,
		Name:    req.Name,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(feestructure)

}

func (h *Apiconfig) DeleteFeeStructure(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	err = h.DB.DeleteFeeStructure(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Apiconfig) CreateFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type request struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
	}
	var req request
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructureitem, err := h.DB.CreateFeeStructureItem(r.Context(), database.CreateFeeStructureItemParams{
		FeeStructureID: id,
		Code:           req.Code,
		Description:    req.Description,
		Amount:         req.Amount,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(feestructureitem)
}

func (h *Apiconfig) GetFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructureitem, err := h.DB.GetFeeStructureItem(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(feestructureitem)

}
func (h *Apiconfig) GetFeeStructureItems(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructureitems, err := h.DB.GetFeeStructureItems(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(feestructureitems)

}

func (h *Apiconfig) UpdateFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type request struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Amount      string `json:"amount"`
	}
	var req request
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feestructureitem, err := h.DB.UpdateFeeStructureItem(r.Context(), database.UpdateFeeStructureItemParams{
		ID:          id,
		Code:        req.Code,
		Description: req.Description,
		Amount:      req.Amount,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(feestructureitem)
}

func (h *Apiconfig) DeleteFeeStructureItem(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	err = h.DB.DeleteFeeStructureItem(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Apiconfig) CreateStudentFeeAccount(
	w http.ResponseWriter,
	r *http.Request,
) {
	type request struct {
		StudentID      uuid.UUID `json:"studentId"`
		FeeStructureID uuid.UUID `json:"feeStructureId"`
	}

	var req request

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.StudentID == uuid.Nil || req.FeeStructureID == uuid.Nil {
		http.Error(
			w,
			"studentId and feeStructureId are required",
			http.StatusBadRequest,
		)
		return
	}

	studentFeeAccount, err := h.DB.CreateStudentFeeAccount(
		r.Context(),
		database.CreateStudentFeeAccountParams{
			StudentID: req.StudentID,
			ID:        req.FeeStructureID,
		},
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(studentFeeAccount)
}

func (h *Apiconfig) CreateStudentFeeAccountsBulk(w http.ResponseWriter, r *http.Request) {
	type request struct {
		ClassId       uuid.UUID `json:"classId"`
		FeeStrucureId uuid.UUID `json:"feeStructureId"`
		AmountDue     string    `json:"amountDue"`
	}
	var req request
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	studentFeeAccount, err := h.DB.CreateStudentFeeAccountsBulk(r.Context(), req.FeeStrucureId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(studentFeeAccount)

}

func (h *Apiconfig) GetStudentFeeAccount(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	studentFeeAccount, err := h.DB.GetStudentFeeAccount(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(studentFeeAccount)
}

func (h *Apiconfig) GetStudentFees(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	studentFeeAccounts, err := h.DB.GetStudentFees(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(studentFeeAccounts)
}

func (h *Apiconfig) UpdateStudentFeeAccount(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type request struct {
		AmountDue string `json:"amountDue"`
	}
	req := request{}
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	studentFeeAccount, err := h.DB.UpdateStudentFeeAccount(r.Context(), database.UpdateStudentFeeAccountParams{
		ID:        id,
		AmountDue: req.AmountDue,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(studentFeeAccount)
}

func (h *Apiconfig) CreatePayment(w http.ResponseWriter, r *http.Request) {
	type request struct {
		StudentFeeAccountId uuid.UUID `json:"studentFeeAccountId"`
		Amount              string    `json:"amount"`
		Method              string    `json:"method"`
		TransactionRef      string    `json:"transactionRef"`
		PhoneNumber         string    `json:"phoneNumber"`
	}
	req := request{}
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	payment, err := h.DB.CreatePayment(r.Context(), database.CreatePaymentParams{
		StudentFeeAccountID: req.StudentFeeAccountId,
		Amount:              req.Amount,
		Method:              req.Method,
		TransactionReference: sql.NullString{
			String: req.TransactionRef,
			Valid:  true,
		},
		PhoneNumber: sql.NullString{
			String: req.PhoneNumber,
			Valid:  true,
		},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(payment)
}

func (h *Apiconfig) GetPayment(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	payment, err := h.DB.GetPayment(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(payment)

}

func (h *Apiconfig) GetStudentPayments(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	payments, err := h.DB.GetStudentPayments(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(payments)
}

func (h *Apiconfig) UpdatePaymentStatus(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type request struct {
		Status string `json:"status"`
	}
	req := request{}
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	payment, err := h.DB.UpdatePaymentStatus(r.Context(), database.UpdatePaymentStatusParams{
		ID:     id,
		Status: req.Status,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(payment)
}

func (h *Apiconfig) GetStudentFeeSummary(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	feeSummary, err := h.DB.GetStudentFeeSummary(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(feeSummary)
}
