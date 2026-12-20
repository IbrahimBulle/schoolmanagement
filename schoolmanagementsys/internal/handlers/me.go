package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) GetStudentByUserID(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var profile struct {
		ID                uuid.UUID  `json:"id"`
		Name              string     `json:"name"`
		ClassID           *uuid.UUID `json:"classId"`
		ClassName         string     `json:"className"`
		AdmissionNumber   string     `json:"admissionNumber"`
		ParentPhoneNumber string     `json:"parentPhoneNumber"`
		Status            string     `json:"status"`
	}
	var classID uuid.NullUUID
	var className, parentPhone sql.NullString
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT s.id, u.name, s.class_id, COALESCE(c.name,''), s.admission_number,
		       s.parent_phone_number, s.status
		FROM students s JOIN users u ON u.id=s.user_id
		LEFT JOIN classes c ON c.id=s.class_id
		WHERE s.user_id=$1`, userID).Scan(&profile.ID, &profile.Name, &classID, &className, &profile.AdmissionNumber, &parentPhone, &profile.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student profile not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not load student profile", http.StatusInternalServerError)
		return
	}
	if classID.Valid {
		profile.ClassID = &classID.UUID
	}
	if className.Valid {
		profile.ClassName = className.String
	}
	if parentPhone.Valid {
		profile.ParentPhoneNumber = parentPhone.String
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(profile)
}
func (h *Apiconfig) GetMyUnits(w http.ResponseWriter, r *http.Request) {
	userId, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	student, err := h.DB.GetStudentByUserID(r.Context(), userId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	units, err := h.DB.GetStudentUnits(r.Context(), student.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(units)
}

func (h *Apiconfig) GetMyApprovedMarksByTerm(w http.ResponseWriter, r *http.Request) {
	termId := r.URL.Query().Get("termid")
	userId, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var termid uuid.UUID
	var err error
	if termId == "" {
		termid, err = h.DB.GetActiveTermID(r.Context())
	} else {
		termid, err = uuid.Parse(termId)
	}
	if err != nil {
		http.Error(w, "active term not found or invalid termid", http.StatusNotFound)
		return
	}
	term, err := h.DB.GetTerm(r.Context(), termid)
	if err != nil {
		http.Error(w, "could not load selected term", http.StatusNotFound)
		return
	}
	if requestedYear := r.URL.Query().Get("year"); requestedYear != "" {
		year, parseErr := strconv.ParseInt(requestedYear, 10, 32)
		if parseErr != nil || int32(year) != term.Year {
			http.Error(w, "selected year does not match selected term", http.StatusBadRequest)
			return
		}
	}
	approvedMarks, err := h.DB.GetMyApprovedMarksByTerm(r.Context(), database.GetMyApprovedMarksByTermParams{
		UserID: userId,
		TermID: termid,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	gradingScales, err := loadGradingScales(r.Context(), h.DBConn)
	if err != nil {
		http.Error(w, "could not load CBC grading scale", http.StatusInternalServerError)
		return
	}
	type resultRow struct {
		ID               uuid.UUID `json:"id"`
		UnitName         string    `json:"unitName"`
		TermID           uuid.UUID `json:"termId"`
		Score            string    `json:"score"`
		Status           string    `json:"status"`
		GradeCode        string    `json:"gradeCode"`
		PerformanceLevel string    `json:"performanceLevel"`
		Points           int       `json:"points"`
	}
	results := make([]resultRow, 0, len(approvedMarks))
	for _, mark := range approvedMarks {
		result := resultRow{
			ID: mark.ID, UnitName: mark.UnitName, TermID: mark.TermID,
			Score: mark.Score, Status: mark.Status,
		}
		if score, parseErr := strconv.ParseFloat(mark.Score, 64); parseErr == nil {
			result.GradeCode, result.PerformanceLevel, result.Points = cbcGradeForScore(gradingScales, score)
		}
		results = append(results, result)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(results)

}

func (h *Apiconfig) GetMyTerms(w http.ResponseWriter, r *http.Request) {
	if _, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	terms, err := h.DB.GetAllTerms(r.Context())
	if err != nil {
		http.Error(w, "could not load academic terms", http.StatusInternalServerError)
		return
	}
	sort.Slice(terms, func(i, j int) bool {
		if terms[i].Year == terms[j].Year {
			return terms[i].StartDate.After(terms[j].StartDate)
		}
		return terms[i].Year > terms[j].Year
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(terms)
}

func (h *Apiconfig) GetMyActiveTerm(w http.ResponseWriter, r *http.Request) {
	if _, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	termID, err := h.DB.GetActiveTermID(r.Context())
	if err != nil {
		http.Error(w, "active term not found", http.StatusNotFound)
		return
	}
	term, err := h.DB.GetTerm(r.Context(), termID)
	if err != nil {
		http.Error(w, "could not load active term", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(term)
}

func (h *Apiconfig) GetMyFeeSummary(w http.ResponseWriter, r *http.Request) {
	// Get user ID from JWT/context
	userIDValue := r.Context().Value(auth.UserIDKey)

	userID, ok := userIDValue.(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// Find the student belonging to this user
	student, err := h.DB.GetStudentByUserID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student profile not found", http.StatusNotFound)
			return
		}

		http.Error(w, "failed to get student", http.StatusInternalServerError)
		return
	}

	// Get fee summary using the student's ID
	summary, err := h.DB.GetStudentFeeSummary(
		r.Context(),
		student.ID,
	)
	if err != nil {
		http.Error(w, "failed to get fee summary", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(summary); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (h *Apiconfig) GetMyPayments(w http.ResponseWriter, r *http.Request) {
	// Get user ID from JWT/context
	userIDValue := r.Context().Value(auth.UserIDKey)

	userID, ok := userIDValue.(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// Find the student belonging to this user
	student, err := h.DB.GetStudentByUserID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student profile not found", http.StatusNotFound)
			return
		}

		http.Error(w, "failed to get student", http.StatusInternalServerError)
		return
	}
	payments, err := h.DB.GetStudentPayments(r.Context(), student.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(payments)

}

func (h *Apiconfig) StartMyPayment(w http.ResponseWriter, r *http.Request) {
	type request struct {
		StudentFeeAccountID uuid.UUID `json:"studentFeeAccountId"`
		Amount              string    `json:"amount"`
		Method              string    `json:"method"`
		PhoneNumber         string    `json:"phoneNumber"`
	}

	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.StudentFeeAccountID == uuid.Nil {
		http.Error(w, "studentFeeAccountId is required", http.StatusBadRequest)
		return
	}

	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	amount, err := strconv.ParseFloat(req.Amount, 64)
	if err != nil || amount <= 0 {
		http.Error(w, "amount must be positive", http.StatusBadRequest)
		return
	}

	if req.Method != "mpesa" && req.Method != "cash" && req.Method != "bank" {
		http.Error(w, "invalid payment method", http.StatusBadRequest)
		return
	}
	// 1. Find the authenticated student's profile.
	student, err := h.DB.GetStudentByUserID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student profile not found", http.StatusNotFound)
			return
		}

		http.Error(w, "failed to get student", http.StatusInternalServerError)
		return
	}

	// 2. Retrieve the requested fee account.
	feeAccount, err := h.DB.GetStudentFeeAccount(
		r.Context(),
		req.StudentFeeAccountID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "fee account not found", http.StatusNotFound)
			return
		}

		http.Error(w, "failed to get fee account", http.StatusInternalServerError)
		return
	}

	// 3. Ensure this fee account belongs to the authenticated student.
	if feeAccount.StudentID != student.ID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if req.Method == "mpesa" {
		result, status, err := h.startMPesaPayment(r.Context(), req.StudentFeeAccountID, req.Amount, req.PhoneNumber)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(result)
		return
	}

	// Payment status and transaction reference must not be trusted
	// from the client. New payments should start as pending.
	//
	// This call assumes your CreatePayment query has been changed
	// to set status = 'pending' in SQL.
	payment, err := h.DB.CreatePayment(r.Context(), database.CreatePaymentParams{
		StudentFeeAccountID: req.StudentFeeAccountID,
		Amount:              req.Amount,
		Method:              req.Method,
		TransactionReference: sql.NullString{
			Valid: false,
		},
		PhoneNumber: sql.NullString{
			String: req.PhoneNumber,
			Valid:  req.PhoneNumber != "",
		},
	})
	if err != nil {
		http.Error(w, "failed to create payment", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(payment); err != nil {
		return
	}
}
