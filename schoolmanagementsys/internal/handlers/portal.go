package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

type portalStudent struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	AdmissionNumber string    `json:"admissionNumber"`
	ClassName       string    `json:"className"`
	Status          string    `json:"status"`
	Relationship    string    `json:"relationship"`
}

// portalStudents lists every student the signed-in portal account may see:
// their own student record (for a student login) and linked children (for a
// guardian login). Student and parent share one role and one portal.
func (h *Apiconfig) portalStudents(r *http.Request) ([]portalStudent, error) {
	school := schoolID(r)
	uid := userID(r)
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT s.id, u.name, s.admission_number, COALESCE(c.name, ''), s.status,
		       CASE WHEN s.user_id = $2 THEN 'self' ELSE 'child' END
		FROM students s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE s.school_id = $1
		  AND (
		      s.user_id = $2
		      OR EXISTS (
		          SELECT 1 FROM guardian_links g
		          WHERE g.student_id = s.id AND g.portal_user_id = $2 AND g.school_id = $1
		      )
		  )
		ORDER BY (s.user_id = $2) DESC, u.name`, school, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]portalStudent, 0)
	for rows.Next() {
		var p portalStudent
		if err := rows.Scan(&p.ID, &p.Name, &p.AdmissionNumber, &p.ClassName, &p.Status, &p.Relationship); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (h *Apiconfig) canAccessStudent(r *http.Request, studentID uuid.UUID) (bool, error) {
	var allowed bool
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT EXISTS (
			SELECT 1 FROM students s
			WHERE s.id = $1 AND s.school_id = $2
			  AND (
			      s.user_id = $3
			      OR EXISTS (
			          SELECT 1 FROM guardian_links g
			          WHERE g.student_id = s.id AND g.portal_user_id = $3 AND g.school_id = $2
			      )
			  )
		)`, studentID, schoolID(r), userID(r)).Scan(&allowed)
	return allowed, err
}

func (h *Apiconfig) authorizePortalStudent(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return uuid.Nil, false
	}
	allowed, err := h.canAccessStudent(r, studentID)
	if err != nil {
		http.Error(w, "could not check access", http.StatusInternalServerError)
		return uuid.Nil, false
	}
	if !allowed {
		http.Error(w, "student not found", http.StatusNotFound)
		return uuid.Nil, false
	}
	return studentID, true
}

func (h *Apiconfig) PortalStudents(w http.ResponseWriter, r *http.Request) {
	students, err := h.portalStudents(r)
	if err != nil {
		http.Error(w, "could not load students", http.StatusInternalServerError)
		return
	}
	writeJSON(w, students)
}

func (h *Apiconfig) PortalTerms(w http.ResponseWriter, r *http.Request) {
	terms, err := h.DB.GetAllTerms(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "could not load terms", http.StatusInternalServerError)
		return
	}
	writeJSON(w, terms)
}

func (h *Apiconfig) PortalStudentResults(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	term, err := h.resolveTermID(r, schoolID(r), r.URL.Query().Get("termid"))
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
	results, err := h.loadStudentResults(r, schoolID(r), studentID, term.ID)
	if err != nil {
		http.Error(w, "could not load results", http.StatusInternalServerError)
		return
	}
	writeJSON(w, results)
}

func (h *Apiconfig) PortalStudentFees(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	summary, err := h.DB.GetStudentFeeSummary(r.Context(), database.GetStudentFeeSummaryParams{
		StudentID: studentID,
		SchoolID:  schoolID(r),
	})
	if err != nil {
		http.Error(w, "could not load fee summary", http.StatusInternalServerError)
		return
	}
	writeJSON(w, summary)
}

func (h *Apiconfig) PortalStudentPaymentsList(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	payments, err := h.DB.GetStudentPayments(r.Context(), database.GetStudentPaymentsParams{
		StudentID: studentID,
		SchoolID:  schoolID(r),
	})
	if err != nil {
		http.Error(w, "could not load payments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, payments)
}

func (h *Apiconfig) PortalStudentPay(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	h.startStudentPortalPayment(w, r, studentID)
}

func (h *Apiconfig) PortalStudentProfile(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	var profile portalStudent
	err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT s.id, u.name, s.admission_number, COALESCE(c.name, ''), s.status,
		       CASE WHEN s.user_id = $3 THEN 'self' ELSE 'child' END
		FROM students s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE s.id = $1 AND s.school_id = $2`, studentID, schoolID(r), userID(r)).
		Scan(&profile.ID, &profile.Name, &profile.AdmissionNumber, &profile.ClassName, &profile.Status, &profile.Relationship)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "student not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("could not load profile"), http.StatusInternalServerError)
		return
	}
	writeJSON(w, profile)
}

func (h *Apiconfig) PortalStudentUnits(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	units, err := h.DB.GetStudentUnits(r.Context(), database.GetStudentUnitsParams{
		StudentID: studentID,
		SchoolID:  schoolID(r),
	})
	if err != nil {
		http.Error(w, "could not load units", http.StatusInternalServerError)
		return
	}
	writeJSON(w, units)
}
