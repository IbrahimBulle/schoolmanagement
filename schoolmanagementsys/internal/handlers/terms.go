package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateTerm(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name      string `json:"name"`
		Year      int32  `json:"year"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		http.Error(w, "invalid start date", http.StatusBadRequest)
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		http.Error(w, "invalid end date", http.StatusBadRequest)
		return
	}
	term, err := h.DB.CreateTerm(r.Context(), database.CreateTermParams{
		Name:      req.Name,
		Year:      req.Year,
		StartDate: startDate,
		EndDate:   endDate,
		SchoolID:  school,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "this term already exists", http.StatusConflict)
			return
		}
		http.Error(w, "could not create term; check the name, year and dates", http.StatusBadRequest)
		return
	}
	h.audit(r, school, "term.create", "term", term.ID.String(), map[string]any{"name": term.Name, "year": term.Year})
	writeJSONStatus(w, http.StatusCreated, term)
}

func (h *Apiconfig) GetTerm(w http.ResponseWriter, r *http.Request) {
	termID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid term id", http.StatusBadRequest)
		return
	}
	term, err := h.DB.GetTerm(r.Context(), database.GetTermParams{ID: termID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "term not found", http.StatusNotFound)
		return
	}
	writeJSON(w, term)
}

func (h *Apiconfig) GetAllTerms(w http.ResponseWriter, r *http.Request) {
	terms, err := h.DB.GetAllTerms(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "could not load terms", http.StatusInternalServerError)
		return
	}
	writeJSON(w, terms)
}

func (h *Apiconfig) GetTermsByYear(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.ParseInt(r.URL.Query().Get("year"), 10, 32)
	if err != nil {
		http.Error(w, "invalid year", http.StatusBadRequest)
		return
	}
	terms, err := h.DB.GetTermsByYear(r.Context(), database.GetTermsByYearParams{Year: int32(year), SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "could not load terms", http.StatusInternalServerError)
		return
	}
	writeJSON(w, terms)
}

func (h *Apiconfig) UpdateTerm(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	termID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid term id", http.StatusBadRequest)
		return
	}
	var req struct {
		Name      string `json:"name"`
		Year      int32  `json:"year"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
		Status    string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		http.Error(w, "invalid start date", http.StatusBadRequest)
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		http.Error(w, "invalid end date", http.StatusBadRequest)
		return
	}
	if req.Status != "upcoming" && req.Status != "active" && req.Status != "closed" {
		http.Error(w, "invalid term status", http.StatusBadRequest)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update term", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if req.Status == "active" {
		// Only one active term per school.
		if _, err := tx.ExecContext(r.Context(), `UPDATE terms SET status='closed' WHERE school_id=$1 AND status='active' AND id<>$2`, school, termID); err != nil {
			http.Error(w, "could not update term", http.StatusInternalServerError)
			return
		}
	}
	term, err := h.DB.WithTx(tx).UpdateTerm(r.Context(), database.UpdateTermParams{
		ID:        termID,
		Name:      req.Name,
		Year:      req.Year,
		StartDate: startDate,
		EndDate:   endDate,
		Status:    req.Status,
		SchoolID:  school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "term not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not update term", http.StatusBadRequest)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not update term", http.StatusInternalServerError)
		return
	}
	if req.Status == "active" {
		if _, err := h.issueTermInvoices(r.Context(), school, term.ID); err != nil {
			http.Error(w, "term activated but student invoices could not be issued", http.StatusInternalServerError)
			return
		}
	}
	h.audit(r, school, "term.update", "term", termID.String(), map[string]any{"status": req.Status})
	writeJSON(w, term)
}
