package handlers

import (
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) AssignUnits(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		UnitId string `json:"unitId"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	unitID, err := uuid.Parse(req.UnitId)
	if err != nil {
		http.Error(w, "invalid unit id", http.StatusBadRequest)
		return
	}
	studentUnit, err := h.DB.AssignStudentUnits(r.Context(), database.AssignStudentUnitsParams{
		StudentID: studentID,
		UnitID:    unitID,
		SchoolID:  school,
	})
	if err != nil {
		http.Error(w, "student or unit not found in your school, or the unit is already assigned", http.StatusBadRequest)
		return
	}
	writeJSONStatus(w, http.StatusCreated, studentUnit)
}

func (h *Apiconfig) GetStudentUnits(w http.ResponseWriter, r *http.Request) {
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	studentUnits, err := h.DB.GetStudentUnits(r.Context(), database.GetStudentUnitsParams{StudentID: studentID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to get student units", http.StatusInternalServerError)
		return
	}
	writeJSON(w, studentUnits)
}

func (h *Apiconfig) DeleteStudentUnit(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	studentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	unitID, err := uuid.Parse(r.PathValue("unitid"))
	if err != nil {
		http.Error(w, "invalid unit id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteStudentUnit(r.Context(), database.DeleteStudentUnitParams{StudentID: studentID, UnitID: unitID, SchoolID: school}); err != nil {
		http.Error(w, "failed to delete student unit", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
