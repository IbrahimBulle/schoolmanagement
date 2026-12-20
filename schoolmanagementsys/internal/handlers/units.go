package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateUnit(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name    string    `json:"name"`
		ClassID uuid.UUID `json:"classId"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "unit name is required", http.StatusBadRequest)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "failed to create unit", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var unit database.Unit
	err = tx.QueryRowContext(r.Context(),
		`INSERT INTO units(name, school_id) VALUES($1,$2) RETURNING id, name, created_at, class_id`,
		req.Name, school).Scan(&unit.ID, &unit.Name, &unit.CreatedAt, &unit.ClassID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "a unit with this name already exists", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create unit", http.StatusInternalServerError)
		return
	}
	if req.ClassID != uuid.Nil {
		var classOK bool
		if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1 AND school_id=$2)`, req.ClassID, school).Scan(&classOK); err != nil || !classOK {
			http.Error(w, "class not found in your school", http.StatusBadRequest)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE units SET class_id=$1 WHERE id=$2 AND school_id=$3`, req.ClassID, unit.ID, school); err != nil {
			http.Error(w, "failed to create unit", http.StatusInternalServerError)
			return
		}
		unit.ClassID = uuid.NullUUID{UUID: req.ClassID, Valid: true}
		// Assign the new class unit to existing students in that class.
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO student_units(student_id, unit_id, school_id)
			SELECT s.id, $1, s.school_id FROM students s WHERE s.class_id=$2 AND s.school_id=$3
			ON CONFLICT (student_id, unit_id) DO NOTHING`, unit.ID, req.ClassID, school); err != nil {
			http.Error(w, "failed to create unit", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to create unit", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "unit.create", "unit", unit.ID.String(), map[string]any{"name": unit.Name})
	writeJSONStatus(w, http.StatusCreated, unit)
}

func (h *Apiconfig) GetAllUnits(w http.ResponseWriter, r *http.Request) {
	units, err := h.DB.GetAllUnits(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "failed to get units", http.StatusInternalServerError)
		return
	}
	writeJSON(w, units)
}

func (h *Apiconfig) UpdateUnit(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid unit id", http.StatusBadRequest)
		return
	}
	var req struct {
		Name    string    `json:"name"`
		ClassID uuid.UUID `json:"classId"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	unit, err := h.DB.UpdateUnit(r.Context(), database.UpdateUnitParams{ID: id, Name: strings.TrimSpace(req.Name), SchoolID: school})
	if err != nil {
		if errors.Is(err, errNoRows) || strings.Contains(err.Error(), "no rows") {
			http.Error(w, "unit not found", http.StatusNotFound)
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "a unit with this name already exists", http.StatusConflict)
			return
		}
		http.Error(w, "failed to update unit", http.StatusInternalServerError)
		return
	}
	if req.ClassID != uuid.Nil {
		var classOK bool
		if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1 AND school_id=$2)`, req.ClassID, school).Scan(&classOK); err != nil || !classOK {
			http.Error(w, "class not found in your school", http.StatusBadRequest)
			return
		}
		if _, err := h.DBConn.ExecContext(r.Context(), `UPDATE units SET class_id=$1 WHERE id=$2 AND school_id=$3`, req.ClassID, id, school); err != nil {
			http.Error(w, "failed to update unit", http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, unit)
}

func (h *Apiconfig) DeleteUnit(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid unit id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteUnit(r.Context(), database.DeleteUnitParams{ID: id, SchoolID: schoolID(r)}); err != nil {
		http.Error(w, "cannot delete this unit because it is in use", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errNoRows = errors.New("no rows")
