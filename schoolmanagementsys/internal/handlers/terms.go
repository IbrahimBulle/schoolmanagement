package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateTerm(w http.ResponseWriter, r *http.Request) {
	type request struct {
		Name      string `json:"name"`
		Year      int32  `json:"year"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}

	req := request{}
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	term, err := h.DB.CreateTerm(r.Context(), database.CreateTermParams{
		Name:      req.Name,
		Year:      req.Year,
		StartDate: startDate,
		EndDate:   endDate,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(term)

}

func (h *Apiconfig) GetTerm(w http.ResponseWriter, r *http.Request) {
	termId := r.PathValue("id")
	termid, err := uuid.Parse(termId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	term, err := h.DB.GetTerm(r.Context(), termid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(term)

}
func (h *Apiconfig) GetAllTerms(w http.ResponseWriter, r *http.Request) {
	terms, err := h.DB.GetAllTerms(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(terms)
}
func (h *Apiconfig) GetTermsByYear(w http.ResponseWriter, r *http.Request) {
	yearstr := r.URL.Query().Get("year")
	year, err := strconv.ParseInt(yearstr, 10, 32)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	terms, err := h.DB.GetTermsByYear(r.Context(), int32(year))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(terms)

}

func (h *Apiconfig) UpdateTerm(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	termid, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type request struct {
		Name      string `json:"name"`
		Year      int32  `json:"year"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
		Status    string `json:"status"`
	}
	req := request{}
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	term, err := h.DB.UpdateTerm(r.Context(), database.UpdateTermParams{
		ID:        termid,
		Name:      req.Name,
		Year:      req.Year,
		StartDate: startDate,
		EndDate:   endDate,
		Status:    req.Status,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Status == "active" {
		if _, err := h.issueTermInvoices(r.Context(), term.ID); err != nil {
			http.Error(w, "term activated but student invoices could not be issued", http.StatusInternalServerError)
			return
		}
	}
	if req.Status == "closed" {
		if err := h.IssueNextTermInvoices(r.Context()); err != nil {
			http.Error(w, "term closed but next-term invoices could not be issued", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(term)
}
