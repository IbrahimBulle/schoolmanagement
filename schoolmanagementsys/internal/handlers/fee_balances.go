package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
)

func getFeeStructureParams(id, school uuid.UUID) database.GetFeeStructureParams {
	return database.GetFeeStructureParams{ID: id, SchoolID: school}
}

func getFeeStructureItemsParams(id, school uuid.UUID) database.GetFeeStructureItemsParams {
	return database.GetFeeStructureItemsParams{FeeStructureID: id, SchoolID: school}
}

func dbFeeStructureItemsParams(id, school uuid.UUID) database.GetFeeStructureItemsParams {
	return database.GetFeeStructureItemsParams{FeeStructureID: id, SchoolID: school}
}

// DownloadFeeBalancesPDF returns a PDF of one fee structure (legacy alias).
func (h *Apiconfig) DownloadFeeBalancesPDF(w http.ResponseWriter, r *http.Request) {
	h.DownloadFeeStructurePDF(w, r)
}

func (h *Apiconfig) DownloadClassFeeBalancesPDF(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	classID, err := uuid.Parse(r.PathValue("classId"))
	if err != nil {
		http.Error(w, "invalid class ID", http.StatusBadRequest)
		return
	}
	var className string
	err = h.DBConn.QueryRowContext(r.Context(), `SELECT name FROM classes WHERE id=$1 AND school_id=$2`, classID, school).Scan(&className)
	if err != nil {
		http.Error(w, "class not found", http.StatusNotFound)
		return
	}
	brand := h.loadSchoolBrand(r.Context(), school)
	schoolName := brand.Name
	if schoolName == "" {
		schoolName = h.schoolName(r, school)
	}
	balances, err := h.DB.GetClassFeeBalances(r.Context(), database.GetClassFeeBalancesParams{ClassID: classID, SchoolID: school})
	if err != nil {
		http.Error(w, "failed to load class fee balances", http.StatusInternalServerError)
		return
	}
	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AddPage()
	if !addPDFLogo(pdf, brand.Logo, 15, 14, 20) {
		pdf.SetDrawColor(185, 193, 188)
		pdf.Rect(15, 14, 20, 20, "D")
		pdf.SetFont("Arial", "B", 13)
		initial := "S"
		if trimmed := strings.TrimSpace(schoolName); trimmed != "" {
			initial = strings.ToUpper(trimmed[:1])
		}
		pdf.SetXY(15, 18)
		pdf.CellFormat(20, 12, initial, "", 0, "C", false, 0, "")
	}
	pdf.SetXY(40, 13)
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(242, 10, schoolName+" - STUDENT FEE BALANCES", "", 1, "L", false, 0, "")
	pdf.SetX(40)
	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 110, 105)
	subline := strings.TrimSpace(strings.Join(nonEmptyStrings(brand.Level, brand.Location, brand.Contact), " · "))
	if subline != "" {
		pdf.CellFormat(242, 6, subline, "", 1, "L", false, 0, "")
		pdf.SetX(40)
	}
	pdf.SetTextColor(35, 45, 39)
	pdf.SetFont("Arial", "", 11)
	pdf.CellFormat(242, 7, fmt.Sprintf("Class: %s", className), "", 1, "L", false, 0, "")
	pdf.Ln(5)
	widths := []float64{57, 48, 47, 47, 55}
	headers := []string{"Student", "Admission number", "Billed (KES)", "Paid (KES)", "Remaining (KES)"}
	pdf.SetFillColor(226, 240, 228)
	pdf.SetDrawColor(190, 211, 194)
	pdf.SetTextColor(37, 73, 58)
	pdf.SetFont("Arial", "B", 10)
	for i, heading := range headers {
		pdf.CellFormat(widths[i], 9, heading, "1", 0, "L", true, 0, "")
	}
	pdf.Ln(-1)
	pdf.SetTextColor(35, 45, 39)
	pdf.SetFont("Arial", "", 9)
	var billedTotal, paidTotal, remainingTotal float64
	for _, balance := range balances {
		billed, parseErr := strconv.ParseFloat(balance.TotalFees, 64)
		if parseErr != nil {
			http.Error(w, "invalid billed amount in class balances", http.StatusInternalServerError)
			return
		}
		paid, parseErr := strconv.ParseFloat(balance.AmountPaid, 64)
		if parseErr != nil {
			http.Error(w, "invalid paid amount in class balances", http.StatusInternalServerError)
			return
		}
		remaining, parseErr := strconv.ParseFloat(balance.OutstandingBalance, 64)
		if parseErr != nil {
			http.Error(w, "invalid remaining amount in class balances", http.StatusInternalServerError)
			return
		}
		billedTotal += billed
		paidTotal += paid
		remainingTotal += remaining
		values := []string{balance.StudentName, balance.AdmissionNumber, fmt.Sprintf("%.2f", billed), fmt.Sprintf("%.2f", paid), fmt.Sprintf("%.2f", remaining)}
		for i, value := range values {
			alignment := "L"
			if i >= 2 {
				alignment = "R"
			}
			pdf.CellFormat(widths[i], 8, value, "1", 0, alignment, false, 0, "")
		}
		pdf.Ln(-1)
	}
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(widths[0]+widths[1], 9, "TOTAL", "1", 0, "R", true, 0, "")
	pdf.CellFormat(widths[2], 9, fmt.Sprintf("%.2f", billedTotal), "1", 0, "R", true, 0, "")
	pdf.CellFormat(widths[3], 9, fmt.Sprintf("%.2f", paidTotal), "1", 0, "R", true, 0, "")
	pdf.CellFormat(widths[4], 9, fmt.Sprintf("%.2f", remainingTotal), "1", 1, "R", true, 0, "")
	var output bytes.Buffer
	if err := pdf.Output(&output); err != nil {
		http.Error(w, "failed to generate PDF", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="class-fee-balances-%s.pdf"`, classID))
	w.Header().Set("Content-Length", strconv.Itoa(output.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(output.Bytes())
}

func (h *Apiconfig) schoolName(r *http.Request, school uuid.UUID) string {
	var name string
	_ = h.DBConn.QueryRowContext(r.Context(), `SELECT name FROM schools WHERE id=$1`, school).Scan(&name)
	if name == "" {
		name = "School"
	}
	return name
}
