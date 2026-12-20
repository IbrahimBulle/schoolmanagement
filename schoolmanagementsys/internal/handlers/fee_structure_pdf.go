
package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
)

func (h *Apiconfig) DownloadFeeStructurePDF(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Get the fee structure ID from the URL.
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid fee structure ID", http.StatusBadRequest)
		return
	}

	// Fetch the fee structure.
	feeStructure, err := h.DB.GetFeeStructure(r.Context(), id)
	if err != nil {
		http.Error(w, "failed to fetch fee structure", http.StatusInternalServerError)
		return
	}

	// Fetch its fee items.
	items, err := h.DB.GetFeeStructureItems(r.Context(), id)
	if err != nil {
		http.Error(w, "failed to fetch fee items", http.StatusInternalServerError)
		return
	}

	// Create the PDF.
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AddPage()

	// Document heading.
	pdf.SetFont("Arial", "B", 18)
	pdf.CellFormat(180, 12, "SCHOOL FEES STRUCTURE", "", 1, "C", false, 0, "")
	pdf.Ln(3)

	pdf.SetFont("Arial", "", 11)
	pdf.CellFormat(180, 8, fmt.Sprintf("Fee Structure: %s", feeStructure.Name), "", 1, "L", false, 0, "")
	pdf.CellFormat(180, 8, fmt.Sprintf("Reference: %s", id.String()), "", 1, "L", false, 0, "")
	pdf.Ln(5)

	// Table headings.
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(25, 9, "Code", "1", 0, "C", false, 0, "")
	pdf.CellFormat(85, 9, "Description", "1", 0, "C", false, 0, "")
	pdf.CellFormat(60, 9, "Amount (KES)", "1", 1, "C", false, 0, "")

	// Fee items and total.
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

	// Total payable.
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(110, 10, "TOTAL PAYABLE (KES)", "1", 0, "R", false, 0, "")
	pdf.CellFormat(60, 10, fmt.Sprintf("%.2f", total), "1", 1, "R", false, 0, "")

	// Footer.
	pdf.Ln(10)
	pdf.SetFont("Arial", "I", 9)
	pdf.CellFormat(180, 7, "Please keep this fee structure for your records.", "", 1, "C", false, 0, "")

	// Write PDF into memory before sending it to the browser.
	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		http.Error(w, "failed to generate PDF", http.StatusInternalServerError)
		return
	}

	// Tell the browser to download the PDF.
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set(
		"Content-Disposition",
		fmt.Sprintf(`attachment; filename="fee-structure-%s.pdf"`, id.String()),
	)
	w.Header().Set("Content-Length", strconv.Itoa(buffer.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buffer.Bytes())
}