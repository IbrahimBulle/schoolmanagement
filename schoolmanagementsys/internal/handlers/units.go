package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateUnit(w http.ResponseWriter, r *http.Request) {
	type request struct {
		Name string `json:"name"`
	}

	req := request{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
    http.Error(w, "invalid request body", http.StatusBadRequest)
    return
}
	unit, err := h.DB.CreateUnit(r.Context(), req.Name)
	if err != nil {
		http.Error(w, "failed to create unit", http.StatusInternalServerError)
		w.Write([]byte(err.Error()))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(unit)

}

func (h *Apiconfig) GetAllUnits(w http.ResponseWriter, r *http.Request) {
	units, err := h.DB.GetAllUnits(r.Context())
	if err != nil {
		http.Error(w, "failed to get units", http.StatusInternalServerError)
		w.Write([]byte(err.Error()))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(units)
}

func (h *Apiconfig) UpdateUnit(w http.ResponseWriter, r *http.Request) {
	type request struct {
		Name string `json:"name"`
	}
	req := request{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
    http.Error(w, "invalid request body", http.StatusBadRequest)
    return
}
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
    http.Error(w, "invalid unit id", http.StatusBadRequest)
    return
}
	unit, err := h.DB.UpdateUnit(r.Context(), database.UpdateUnitParams{
		ID:   id,
		Name: req.Name,
	})
	if err != nil {
		http.Error(w, "failed to update unit", http.StatusInsufficientStorage)
		w.Write([]byte(err.Error()))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(unit)

}
func (h *Apiconfig) DeleteUnit(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
    http.Error(w, "invalid unit id", http.StatusBadRequest)
    return
}
	err = h.DB.DeleteUnit(r.Context(), id)
	if err != nil {
		http.Error(w, "failed to delete unit", http.StatusInternalServerError)
		w.Write([]byte(err.Error()))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNoContent)

}


