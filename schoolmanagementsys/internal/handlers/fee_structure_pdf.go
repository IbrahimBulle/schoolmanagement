package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
)

func (h *Apiconfig) DownloadFeeStructurePDF(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure ID", http.StatusBadRequest)
		return
	}
	structure, err := h.DB.GetFeeStructure(r.Context(), getFeeStructureParams(id, school))
	if err != nil {
		http.Error(w, "fee structure not found", http.StatusNotFound)
		return
	}
	items, err := h.DB.GetFeeStructureItems(r.Context(), getFeeStructureItemsParams(id, school))
	if err != nil {
		http.Error(w, "failed to fetch fee items", http.StatusInternalServerError)
		return
	}
	brand := h.loadSchoolBrand(r.Context(), school)
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AddPage()
	if !addPDFLogo(pdf, brand.Logo, 15, 15, 26) {
		pdf.SetDrawColor(185, 193, 188)
		pdf.Rect(15, 15, 26, 26, "D")
		pdf.SetFont("Arial", "B", 16)
		initial := "S"
		if trimmed := strings.TrimSpace(brand.Name); trimmed != "" {
			initial = strings.ToUpper(trimmed[:1])
		}
		pdf.SetXY(15, 21)
		pdf.CellFormat(26, 12, initial, "", 0, "C", false, 0, "")
	}
	pdf.SetXY(45, 16)
	pdf.SetFont("Arial", "B", 15)
	pdf.CellFormat(150, 9, brand.Name, "", 1, "L", false, 0, "")
	pdf.SetX(45)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(100, 110, 105)
	subline := strings.TrimSpace(strings.Join(nonEmptyStrings(brand.Level, brand.Location, brand.Contact), " · "))
	if subline != "" {
		pdf.CellFormat(150, 6, subline, "", 1, "L", false, 0, "")
	}
	pdf.SetY(46)
	pdf.SetTextColor(35, 52, 43)
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(180, 11, "SCHOOL FEES STRUCTURE", "", 1, "C", false, 0, "")
	pdf.Ln(3)
	pdf.SetFont("Arial", "", 11)
	pdf.CellFormat(180, 8, fmt.Sprintf("Fee Structure: %s", structure.Name), "", 1, "L", false, 0, "")
	pdf.CellFormat(180, 8, fmt.Sprintf("Reference: %s", id.String()), "", 1, "L", false, 0, "")
	pdf.Ln(5)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(25, 9, "Code", "1", 0, "C", false, 0, "")
	pdf.CellFormat(85, 9, "Description", "1", 0, "C", false, 0, "")
	pdf.CellFormat(60, 9, "Amount (KES)", "1", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	total := 0.0
	for _, item := range items {
		amount, err := strconv.ParseFloat(item.Amount, 64)
		if err != nil {
			http.Error(w, "invalid amount in fee structure", http.StatusInternalServerError)
			return
		}
		total += amount
		pdf.CellFormat(25, 9, item.Code, "1", 0, "L", false, 0, "")
		pdf.CellFormat(85, 9, item.Description, "1", 0, "L", false, 0, "")
		pdf.CellFormat(60, 9, fmt.Sprintf("%.2f", amount), "1", 1, "R", false, 0, "")
	}
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(110, 10, "TOTAL PAYABLE (KES)", "1", 0, "R", false, 0, "")
	pdf.CellFormat(60, 10, fmt.Sprintf("%.2f", total), "1", 1, "R", false, 0, "")
	pdf.Ln(10)
	pdf.SetFont("Arial", "I", 9)
	pdf.CellFormat(180, 7, "Please keep this fee structure for your records.", "", 1, "C", false, 0, "")
	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		http.Error(w, "failed to generate PDF", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="fee-structure-%s.pdf"`, id.String()))
	w.Header().Set("Content-Length", strconv.Itoa(buffer.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buffer.Bytes())
}
