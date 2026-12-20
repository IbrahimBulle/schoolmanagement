package handlers

import (
	"encoding/json"
	"net/http"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func(h *Apiconfig) CreateClasses(w http.ResponseWriter , r *http.Request){
	type request struct{
		Name string `json:"className"`
	}

	var req request
	json.NewDecoder(r.Body).Decode(&req)
	if req.Name==""{
		http.Error(w,"Class name is must",http.StatusForbidden)
		return
	}
    class,err:=h.DB.CreateClass(r.Context(),req.Name)
	if err!=nil{
		http.Error(w,"failed to create a class",http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(class)
}

func(h *Apiconfig) GetAllClasses(w http.ResponseWriter , r *http.Request){
	classes,err:=h.DB.GetAllClasses(r.Context())
	if err!=nil{
		http.Error(w,"failed to get classes",http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classes)
}

func(h *Apiconfig) UpdateClass(w http.ResponseWriter , r * http.Request){
	type Request struct{
		Name string `json:"className"`
	}
	req:=Request{}
	json.NewDecoder(r.Body).Decode(&req)
	idstr:=r.PathValue("id")
	id,_:=uuid.Parse(idstr)
	class,err:=h.DB.UpdateClass(r.Context(),database.UpdateClassParams{
		ID:id,
		Name: req.Name,
	})
	if err!=nil{
		http.Error(w,"failed to update classes",http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(class)
}

func(h *Apiconfig) DeleteClass(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("id")
	id,_:=uuid.Parse(idstr)
	class,err:=h.DB.DeleteClass(r.Context(),id)
	if err!=nil{
		http.Error(w,"fialed to delete the class",http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(class)
}