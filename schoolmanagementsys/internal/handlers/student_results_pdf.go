package handlers

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
)

// DownloadMyResultsPDF returns the signed-in student's own result slip.
func (h *Apiconfig) DownloadMyResultsPDF(w http.ResponseWriter, r *http.Request) {
	student, err := h.ownStudent(r)
	if err != nil {
		http.Error(w, "student profile not found", http.StatusNotFound)
		return
	}
	h.writeStudentResultsPDF(w, r, schoolID(r), student.ID, r.URL.Query().Get("termid"), r.URL.Query().Get("year"))
}

// DownloadPortalStudentResultsPDF returns a result slip for a student or a
// guardian-linked child.
func (h *Apiconfig) DownloadPortalStudentResultsPDF(w http.ResponseWriter, r *http.Request) {
	studentID, ok := h.authorizePortalStudent(w, r)
	if !ok {
		return
	}
	h.writeStudentResultsPDF(w, r, schoolID(r), studentID, r.URL.Query().Get("termid"), r.URL.Query().Get("year"))
}

func (h *Apiconfig) writeStudentResultsPDF(w http.ResponseWriter, r *http.Request, school, studentID uuid.UUID, rawTermID, rawYear string) {
	var term database.Term
	var err error
	var termID uuid.UUID
	if rawTermID == "" {
		term, err = h.DB.GetActiveTerm(r.Context(), school)
	} else {
		termID, err = uuid.Parse(rawTermID)
		if err == nil {
			term, err = h.DB.GetTerm(r.Context(), database.GetTermParams{ID: termID, SchoolID: school})
		}
	}
	if err != nil {
		http.Error(w, "term not found", http.StatusNotFound)
		return
	}
	if rawYear != "" {
		year, err := strconv.ParseInt(rawYear, 10, 32)
		if err != nil || int32(year) != term.Year {
			http.Error(w, "selected year does not match selected term", http.StatusBadRequest)
			return
		}
	}
	var studentName, admissionNumber, className string
	err = h.DBConn.QueryRowContext(r.Context(), `
		SELECT u.name, s.admission_number, COALESCE(c.name, '')
		FROM students s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE s.id = $1 AND s.school_id = $2`, studentID, school).Scan(&studentName, &admissionNumber, &className)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student profile not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not load student profile", http.StatusInternalServerError)
		return
	}
	results, err := h.loadStudentResults(r, school, studentID, term.ID)
	if err != nil {
		http.Error(w, "could not load approved student marks", http.StatusInternalServerError)
		return
	}
	if len(results) == 0 {
		http.Error(w, "Results are not available for the selected year and exam term.", http.StatusNotFound)
		return
	}
	brand := h.loadSchoolBrand(r.Context(), school)
	schoolName := brand.Name
	if schoolName == "" {
		schoolName = h.schoolName(r, school)
	}
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AddPage()
	if !addPDFLogo(pdf, brand.Logo, 16, 16, 28) {
		pdf.SetDrawColor(185, 193, 188)
		pdf.Rect(16, 16, 28, 28, "D")
		pdf.SetFont("Arial", "B", 18)
		pdf.SetTextColor(35, 52, 43)
		initial := "S"
		if trimmed := strings.TrimSpace(schoolName); trimmed != "" {
			initial = strings.ToUpper(trimmed[:1])
		}
		pdf.SetXY(16, 23)
		pdf.CellFormat(28, 12, initial, "", 0, "C", false, 0, "")
	}
	pdf.SetXY(48, 17)
	pdf.SetTextColor(35, 52, 43)
	pdf.SetFont("Arial", "B", 15)
	pdf.MultiCell(146, 8, schoolName, "", "C", false)
	pdf.SetX(48)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(100, 110, 105)
	subline := strings.TrimSpace(strings.Join(nonEmptyStrings(brand.Level, brand.Location, brand.Contact), " · "))
	if subline != "" {
		pdf.CellFormat(146, 5, subline, "", 1, "C", false, 0, "")
		pdf.SetX(48)
	}
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(146, 6, "OFFICE OF THE PRINCIPAL / ACADEMIC REGISTRAR", "", 1, "C", false, 0, "")
	pdf.SetX(48)
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(146, 8, "PROVISIONAL TRANSCRIPT / RESULT SLIP", "", 1, "C", false, 0, "")
	pdf.SetY(51)
	pdf.SetDrawColor(175, 184, 178)
	pdf.Line(15, 51, 195, 51)
	pdf.Ln(5)
	pdf.SetTextColor(40, 48, 43)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(90, 7, "STUDENT NAME: "+studentName, "", 0, "L", false, 0, "")
	pdf.CellFormat(90, 7, "ADMISSION / REG. NO: "+admissionNumber, "", 1, "R", false, 0, "")
	pdf.CellFormat(90, 7, "CLASS / PROGRAMME: "+className, "", 0, "L", false, 0, "")
	pdf.CellFormat(90, 7, fmt.Sprintf("ACADEMIC YEAR: %d", term.Year), "", 1, "R", false, 0, "")
	pdf.CellFormat(180, 7, "TERM: "+term.Name, "", 1, "L", false, 0, "")
	pdf.Ln(4)
	pdf.SetFillColor(239, 243, 240)
	pdf.SetDrawColor(205, 212, 207)
	pdf.SetTextColor(39, 55, 45)
	pdf.SetFont("Arial", "B", 9)
	widths := []float64{105, 38, 37}
	for i, heading := range []string{"UNIT / COURSE", "MARK (%)", "CBC LEVEL"} {
		pdf.CellFormat(widths[i], 9, heading, "1", 0, "L", true, 0, "")
	}
	pdf.Ln(-1)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(45, 50, 47)
	totalPoints := 0
	for _, mark := range results {
		level := strings.TrimSpace(mark.GradeCode + " " + mark.PerformanceLevel)
		pdf.CellFormat(widths[0], 8, mark.UnitName, "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[1], 8, mark.Score, "1", 0, "R", false, 0, "")
		pdf.CellFormat(widths[2], 8, level, "1", 1, "L", false, 0, "")
		totalPoints += mark.Points
	}
	pdf.Ln(5)
	pdf.SetFont("Arial", "I", 8)
	pdf.CellFormat(180, 6, "This slip shows approved marks only. Keep it for your records.", "", 1, "L", false, 0, "")
	_ = totalPoints
	var output bytes.Buffer
	if err := pdf.Output(&output); err != nil {
		http.Error(w, "failed to generate PDF", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="result-slip-%s.pdf"`, admissionNumber))
	w.Header().Set("Content-Length", strconv.Itoa(output.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(output.Bytes())
}
