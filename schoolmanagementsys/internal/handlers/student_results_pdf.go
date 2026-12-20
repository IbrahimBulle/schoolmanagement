package handlers

import (
	"bytes"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
)

func (h *Apiconfig) DownloadMyResultsPDF(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	termID, err := uuid.Parse(r.URL.Query().Get("termid"))
	if err != nil {
		http.Error(w, "a valid termid is required", http.StatusBadRequest)
		return
	}
	term, err := h.DB.GetTerm(r.Context(), termID)
	if err != nil {
		http.Error(w, "term not found", http.StatusNotFound)
		return
	}
	year, err := strconv.ParseInt(r.URL.Query().Get("year"), 10, 32)
	if err != nil || int32(year) != term.Year {
		http.Error(w, "selected year does not match selected term", http.StatusBadRequest)
		return
	}

	var studentName, admissionNumber, className string
	err = h.DBConn.QueryRowContext(r.Context(), `
		SELECT u.name, s.admission_number, COALESCE(c.name, '')
		FROM students s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE s.user_id = $1`, userID).Scan(&studentName, &admissionNumber, &className)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "student profile not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not load student profile", http.StatusInternalServerError)
		return
	}

	marks, err := h.DB.GetMyApprovedMarksByTerm(r.Context(), database.GetMyApprovedMarksByTermParams{
		UserID: userID,
		TermID: termID,
	})
	if err != nil {
		http.Error(w, "could not load approved student marks", http.StatusInternalServerError)
		return
	}
	gradingScales, err := loadGradingScales(r.Context(), h.DBConn)
	if err != nil {
		http.Error(w, "could not load CBC grading scale", http.StatusInternalServerError)
		return
	}

	schoolName := os.Getenv("SCHOOL_NAME")
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AddPage()
	// Intentionally reserve a blank box so the school can add its logo later.
	pdf.SetDrawColor(185, 193, 188)
	pdf.Rect(16, 16, 28, 28, "D")
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(120, 128, 123)
	pdf.SetXY(16, 27)
	pdf.CellFormat(28, 5, "LOGO", "", 0, "C", false, 0, "")
	pdf.SetXY(48, 17)
	pdf.SetTextColor(35, 52, 43)
	pdf.SetFont("Arial", "B", 15)
	if schoolName == "" {
		schoolName = "Northstar Academy"
	}
	pdf.MultiCell(146, 8, schoolName, "", "C", false)
	pdf.SetX(48)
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
	if len(marks) == 0 {
		pdf.CellFormat(180, 9, "No approved marks are recorded for this term.", "1", 1, "L", false, 0, "")
	}
	for _, mark := range marks {
		grade := "—"
		if score, parseErr := strconv.ParseFloat(mark.Score, 64); parseErr == nil {
			if code, _, points := cbcGradeForScore(gradingScales, score); code != "" {
				grade = fmt.Sprintf("%s (%d)", code, points)
			}
		}
		pdf.CellFormat(widths[0], 8, mark.UnitName, "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[1], 8, mark.Score, "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[2], 8, grade, "1", 1, "L", false, 0, "")
	}

	pdf.Ln(8)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(180, 6, "CBC PERFORMANCE LEVELS", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	var gradingLegend strings.Builder
	for _, scale := range gradingScales {
		fmt.Fprintf(&gradingLegend, "%s (%s): %d-%d%%, %d points\n", scale.Code, scale.PerformanceLevel, scale.MinScore, scale.MaxScore, scale.Points)
	}
	if gradingLegend.Len() == 0 {
		gradingLegend.WriteString("No grading levels are configured.")
	}
	pdf.MultiCell(180, 5, gradingLegend.String(), "", "L", false)

	pdf.Ln(12)
	pdf.SetFont("Arial", "I", 8)
	pdf.SetTextColor(80, 86, 82)
	pdf.MultiCell(180, 5, "This provisional result slip is issued for information purposes only. It is unofficial and is not valid without the school's official stamp and authorised signature.", "", "C", false)
	pdf.Ln(12)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(45, 50, 47)
	pdf.CellFormat(78, 7, "____________________________", "", 0, "C", false, 0, "")
	pdf.CellFormat(24, 7, "", "", 0, "C", false, 0, "")
	pdf.CellFormat(78, 7, "____________________________", "", 1, "C", false, 0, "")
	pdf.CellFormat(78, 6, "Authorised signature", "", 0, "C", false, 0, "")
	pdf.CellFormat(24, 6, "", "", 0, "C", false, 0, "")
	pdf.CellFormat(78, 6, "Official school stamp", "", 1, "C", false, 0, "")

	var output bytes.Buffer
	if err := pdf.Output(&output); err != nil {
		http.Error(w, "failed to generate results PDF", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="provisional-results-`+strconv.Itoa(int(term.Year))+`.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(output.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(output.Bytes())
}
