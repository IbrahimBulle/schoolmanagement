package handlers

import (
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateClasses(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name string `json:"className"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "class name is required", http.StatusBadRequest)
		return
	}
	class, err := h.DB.CreateClass(r.Context(), database.CreateClassParams{Name: req.Name, SchoolID: school})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "a class with this name already exists", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create a class", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "class.create", "class", class.ID.String(), map[string]any{"name": class.Name})
	writeJSONStatus(w, http.StatusCreated, class)
}

func (h *Apiconfig) GetAllClasses(w http.ResponseWriter, r *http.Request) {
	classes, err := h.DB.GetAllClasses(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "failed to get classes", http.StatusInternalServerError)
		return
	}
	writeJSON(w, classes)
}

func (h *Apiconfig) UpdateClass(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid class id", http.StatusBadRequest)
		return
	}
	var req struct {
		Name string `json:"className"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "class name is required", http.StatusBadRequest)
		return
	}
	class, err := h.DB.UpdateClass(r.Context(), database.UpdateClassParams{ID: id, Name: req.Name, SchoolID: school})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "class not found", http.StatusNotFound)
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "a class with this name already exists", http.StatusConflict)
			return
		}
		http.Error(w, "failed to update class", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "class.update", "class", id.String(), map[string]any{"name": class.Name})
	writeJSON(w, class)
}

func (h *Apiconfig) DeleteClass(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid class id", http.StatusBadRequest)
		return
	}
	class, err := h.DB.DeleteClass(r.Context(), database.DeleteClassParams{ID: id, SchoolID: school})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "class not found", http.StatusNotFound)
			return
		}
		if strings.Contains(err.Error(), "foreign key") {
			http.Error(w, "cannot delete a class that has students, units or fees", http.StatusConflict)
			return
		}
		http.Error(w, "failed to delete the class", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "class.delete", "class", id.String(), map[string]any{"name": class.Name})
	writeJSON(w, class)
}
