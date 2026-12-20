package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) AssignUnits(w http.ResponseWriter, r *http.Request) {
	type Request struct{
		UnitId string `json:"unitId"`
	}
	var req Request
	err:=json.NewDecoder(r.Body).Decode(&req)
	if err!=nil{
	http.Error(w, "invalid request body", http.StatusBadRequest)
    return
	}
   studentId,err:=uuid.Parse(r.PathValue("id"))
   if err != nil {
    http.Error(w, "invalid studentid", http.StatusBadRequest)
    return
}
unitId,err:=uuid.Parse(req.UnitId)
   if err != nil {
    http.Error(w, "invalid unit id", http.StatusBadRequest)
    return
}
	studentUnit,err:=h.DB.AssignStudentUnits(r.Context(),database.AssignStudentUnitsParams{
		StudentID: studentId,
		UnitID: unitId,
	})
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(studentUnit)
}

func(h *Apiconfig) GetStudentUnits(w http.ResponseWriter, r *http.Request){
	studentid,err:=uuid.Parse(r.PathValue("id"))
	if err!=nil{
		http.Error(w,"fialed to get studentid",http.StatusBadGateway)
		return
	}
	studentUnits,err:=h.DB.GetStudentUnits(r.Context(),studentid)
	if err!=nil{
		http.Error(w,"failed to get studentunits",http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(studentUnits)
	
}

func(h *Apiconfig) DeleteStudentUnit(w http.ResponseWriter, r *http.Request){
	
	studentid,err:=uuid.Parse(r.PathValue("id"))
	if err!=nil{
		http.Error(w,"failed to get studentid",http.StatusBadRequest)
		return
	}

	unitid,err:=uuid.Parse(r.PathValue("unitid"))
	if err!=nil{
		http.Error(w,"failed to get unitid",http.StatusBadRequest)
		return
	}
	err=h.DB.DeleteStudentUnit(r.Context(),database.DeleteStudentUnitParams{
		StudentID: studentid,
		UnitID: unitid,
	})

	if err!=nil{
		http.Error(w,"failed to delete student unit",http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusNoContent)
}