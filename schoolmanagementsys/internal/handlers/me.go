package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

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

// ownStudent returns the student record owned by the signed-in portal user.
func (h *Apiconfig) ownStudent(r *http.Request) (database.Student, error) {
	return h.DB.GetStudentByUserID(r.Context(), database.GetStudentByUserIDParams{
		UserID:   userID(r),
		SchoolID: schoolID(r),
	})
}

func (h *Apiconfig) GetStudentByUserID(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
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
		WHERE s.user_id=$1 AND s.school_id=$2`, userID(r), school).Scan(&profile.ID, &profile.Name, &classID, &className, &profile.AdmissionNumber, &parentPhone, &profile.Status)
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
	writeJSON(w, profile)
}

func (h *Apiconfig) GetMyUnits(w http.ResponseWriter, r *http.Request) {
	student, err := h.ownStudent(r)
	if err != nil {
		http.Error(w, "student profile not found", http.StatusNotFound)
		return
	}
	units, err := h.DB.GetStudentUnits(r.Context(), database.GetStudentUnitsParams{StudentID: student.ID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "could not load units", http.StatusInternalServerError)
		return
	}
	writeJSON(w, units)
}

// loadStudentResults returns approved marks and CBC grades for one student.
func (h *Apiconfig) loadStudentResults(r *http.Request, school, studentID, termID uuid.UUID) ([]resultRow, error) {
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT m.id, u.name, m.term_id, m.score, m.status
		FROM marks m
		JOIN teaching_assignments ta ON ta.id = m.teaching_assignment_id
		JOIN units u ON u.id = ta.unit_id
		WHERE m.student_id = $1
		  AND m.term_id = $2
		  AND m.school_id = $3
		  AND m.status = 'approved'
		ORDER BY u.name`, studentID, termID, school)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type rawMark struct {
		id, termID  uuid.UUID
		unitName    string
		score, stat string
	}
	raw := make([]rawMark, 0)
	for rows.Next() {
		var m rawMark
		if err := rows.Scan(&m.id, &m.unitName, &m.termID, &m.score, &m.stat); err != nil {
			return nil, err
		}
		raw = append(raw, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	gradingScales, err := loadGradingScales(r.Context(), h.DBConn, school)
	if err != nil {
		return nil, err
	}
	results := make([]resultRow, 0, len(raw))
	for _, mark := range raw {
		result := resultRow{ID: mark.id, UnitName: mark.unitName, TermID: mark.termID, Score: mark.score, Status: mark.stat}
		if score, parseErr := strconv.ParseFloat(mark.score, 64); parseErr == nil {
			result.GradeCode, result.PerformanceLevel, result.Points = cbcGradeForScore(gradingScales, score)
		}
		results = append(results, result)
	}
	return results, nil
}

// resolveTermID returns the requested term (validated against the school) or
// the school's active term when termid is empty.
func (h *Apiconfig) resolveTermID(r *http.Request, school uuid.UUID, rawTermID string) (database.Term, error) {
	if rawTermID == "" {
		term, err := h.DB.GetActiveTerm(r.Context(), school)
		if err != nil {
			return term, errors.New("active term not found")
		}
		return term, nil
	}
	termID, err := uuid.Parse(rawTermID)
	if err != nil {
		return database.Term{}, errors.New("invalid termid")
	}
	term, err := h.DB.GetTerm(r.Context(), database.GetTermParams{ID: termID, SchoolID: school})
	if err != nil {
		return term, errors.New("term not found")
	}
	return term, nil
}

func (h *Apiconfig) GetMyApprovedMarksByTerm(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	student, err := h.ownStudent(r)
	if err != nil {
		http.Error(w, "student profile not found", http.StatusNotFound)
		return
	}
	term, err := h.resolveTermID(r, school, r.URL.Query().Get("termid"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if requestedYear := r.URL.Query().Get("year"); requestedYear != "" {
		year, parseErr := strconv.ParseInt(requestedYear, 10, 32)
		if parseErr != nil || int32(year) != term.Year {
			http.Error(w, "selected year does not match selected term", http.StatusBadRequest)
			return
		}
	}
	results, err := h.loadStudentResults(r, school, student.ID, term.ID)
	if err != nil {
		http.Error(w, "could not load results", http.StatusInternalServerError)
		return
	}
	writeJSON(w, results)
}

func (h *Apiconfig) GetMyTerms(w http.ResponseWriter, r *http.Request) {
	terms, err := h.DB.GetAllTerms(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "could not load academic terms", http.StatusInternalServerError)
		return
	}
	writeJSON(w, terms)
}

func (h *Apiconfig) GetMyActiveTerm(w http.ResponseWriter, r *http.Request) {
	term, err := h.DB.GetActiveTerm(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "active term not found", http.StatusNotFound)
		return
	}
	writeJSON(w, term)
}

func (h *Apiconfig) GetMyFeeSummary(w http.ResponseWriter, r *http.Request) {
	student, err := h.ownStudent(r)
	if err != nil {
		http.Error(w, "student profile not found", http.StatusNotFound)
		return
	}
	summary, err := h.DB.GetStudentFeeSummary(r.Context(), database.GetStudentFeeSummaryParams{
		StudentID: student.ID,
		SchoolID:  schoolID(r),
	})
	if err != nil {
		http.Error(w, "failed to get fee summary", http.StatusInternalServerError)
		return
	}
	writeJSON(w, summary)
}

func (h *Apiconfig) GetMyPayments(w http.ResponseWriter, r *http.Request) {
	student, err := h.ownStudent(r)
	if err != nil {
		http.Error(w, "student profile not found", http.StatusNotFound)
		return
	}
	payments, err := h.DB.GetStudentPayments(r.Context(), database.GetStudentPaymentsParams{
		StudentID: student.ID,
		SchoolID:  schoolID(r),
	})
	if err != nil {
		http.Error(w, "failed to load payments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, payments)
}

// StartMyPayment starts an M-Pesa payment for the signed-in student's own invoice.
func (h *Apiconfig) StartMyPayment(w http.ResponseWriter, r *http.Request) {
	student, err := h.ownStudent(r)
	if err != nil {
		http.Error(w, "student profile not found", http.StatusNotFound)
		return
	}
	h.startStudentPortalPayment(w, r, student.ID)
}

func (h *Apiconfig) startStudentPortalPayment(w http.ResponseWriter, r *http.Request, studentID uuid.UUID) {
	school := schoolID(r)
	var req struct {
		StudentFeeAccountID uuid.UUID `json:"studentFeeAccountId"`
		Amount              string    `json:"amount"`
		Method              string    `json:"method"`
		PhoneNumber         string    `json:"phoneNumber"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.StudentFeeAccountID == uuid.Nil {
		http.Error(w, "studentFeeAccountId is required", http.StatusBadRequest)
		return
	}
	if req.Method != "" && req.Method != "mpesa" {
		http.Error(w, "only M-Pesa is supported for self-service payments", http.StatusBadRequest)
		return
	}
	account, err := h.DB.GetStudentFeeAccount(r.Context(), database.GetStudentFeeAccountParams{
		ID:       req.StudentFeeAccountID,
		SchoolID: school,
	})
	if err != nil {
		http.Error(w, "fee account not found", http.StatusNotFound)
		return
	}
	if account.StudentID != studentID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	result, status, err := h.startMPesaPayment(r.Context(), school, req.StudentFeeAccountID, req.Amount, req.PhoneNumber)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	writeJSONStatus(w, status, result)
}

var _ = json.Marshal
