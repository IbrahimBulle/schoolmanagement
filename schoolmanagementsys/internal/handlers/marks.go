package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"log"
)


func (h *Apiconfig) CreateMark(w http.ResponseWriter, r *http.Request) {
	unitID, err := uuid.Parse(r.PathValue("unitid"))
	if err != nil {
		http.Error(w, "invalid unit ID", http.StatusBadRequest)
		return
	}

	// Get the authenticated user's ID.
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// Convert users.id into teachers.id.
	teacher, err := h.DB.GetTeacherByUserID(r.Context(), userID)
if err != nil {
    log.Printf("GetTeacherByUserID failed for user %s: %v", userID, err)
    http.Error(w, "teacher record not found", http.StatusForbidden)
    return
}

teacherID := teacher.ID

	var req struct {
		StudentID uuid.UUID `json:"studentId"`
		TermID    uuid.UUID `json:"termId"`
		Score     string    `json:"score"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	mark, err := h.DB.CreateMarkForTeacher(
		r.Context(),
		database.CreateMarkForTeacherParams{
			TeacherID: teacherID,
			StudentID: req.StudentID,
			UnitID:    unitID,
			TermID:    req.TermID,
			Score:     req.Score,
		},
	)
	if err != nil {
		log.Printf(
			"CreateMarkForTeacher failed: teacher=%s student=%s unit=%s term=%s: %v",
			teacherID, req.StudentID, unitID, req.TermID, err,
		)
		http.Error(w, "could not create mark; check your teaching assignment and mark data", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(mark); err != nil {
		log.Printf("Failed to encode created mark: %v", err)
	}
}


func(h *Apiconfig) GetMark(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("id")
	id,err:=uuid.Parse(idstr)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	mark,err:=h.DB.GetMark(r.Context(),id)
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(mark)
}

func (h *Apiconfig) GetAllMarks(w http.ResponseWriter, r *http.Request) {
    marks, err := h.DB.GetAllMarks(r.Context())
    if err != nil {
        http.Error(w, "failed to get marks", http.StatusInternalServerError)
        return
    }
type MarkResponse struct {
    ID          uuid.UUID `json:"id"`
    StudentName string    `json:"studentName"`
    UnitName    string    `json:"unitName"`
    TermName    string    `json:"termName"`
    Score       string    `json:"score"`
    Status      string    `json:"status"`
}
   

    response := make([]MarkResponse, 0, len(marks))

    for _, mark := range marks {
        response = append(response, MarkResponse{
			ID: mark.ID,
            StudentName: mark.StudentName,
            UnitName:    mark.UnitName,
            TermName:    mark.TermName,
            Score:       mark.Score,
            Status:      mark.Status,
        })
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusOK)

    if err := json.NewEncoder(w).Encode(response); err != nil {
        return
    }
}

func(h *Apiconfig) GetMarksByStudent(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("student_id")
	stdid,err:=uuid.Parse(idstr)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	marks,err:=h.DB.GetMarksByStudent(r.Context(),stdid)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(marks)

}

func(h *Apiconfig) GetMarksByStudentAndTerm(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("student_id")
	stdid,err:=uuid.Parse(idstr)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}

	termId:=r.URL.Query().Get("term_id")
	termid,err:=uuid.Parse(termId)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	marks,err:=h.DB.GetMarksByStudentAndTerm(r.Context(),database.GetMarksByStudentAndTermParams{
		StudentID: stdid,
		TermID: termid,
	})
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(marks)

}


func(h *Apiconfig) GetMarksByClass(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("class_id")
	cid,err:=uuid.Parse(idstr)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	marks,err:=h.DB.GetMarksByClass(r.Context(),cid)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(marks)

}


func(h *Apiconfig) GetMarksByClassAndTerm(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("class_id")
	cid,err:=uuid.Parse(idstr)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}

	termId:=r.URL.Query().Get("term_id")
	termid,err:=uuid.Parse(termId)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	marks,err:=h.DB.GetMarksByClassAndTerm(r.Context(),database.GetMarksByClassAndTermParams{
		ClassID: cid,
		TermID: termid,
	})
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(marks)

}

func(h *Apiconfig) GetMarksByTeachingAssignment(w http.ResponseWriter, r *http.Request){
	idstr:=r.PathValue("Assignment_id")
	assid,err:=uuid.Parse(idstr)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	marks,err:=h.DB.GetMarksByTeachingAssignment(r.Context(),assid)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(marks)
}

func (h *Apiconfig) UpdateMarkStatus(w http.ResponseWriter, r *http.Request) {
    // 1. Get the mark ID from the URL.
    markID, err := uuid.Parse(r.PathValue("id"))
    if err != nil {
        http.Error(w, "invalid mark ID", http.StatusBadRequest)
        return
    }

    // 2. Get the authenticated admin's user ID from context.
    adminID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
    if !ok {
        http.Error(w, "unauthorized", http.StatusUnauthorized)
        return
    }

    // 3. Read the requested status.
    var req struct {
        Status string `json:"status"`
    }

    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "invalid request body", http.StatusBadRequest)
        return
    }

    // 4. Allow only approved or rejected.
    if req.Status != "approved" && req.Status != "rejected" {
        http.Error(w, "status must be approved or rejected", http.StatusBadRequest)
        return
    }

    // 5. Update the mark.
    mark, err := h.DB.UpdateMarkStatus(
        r.Context(),
        database.UpdateMarkStatusParams{
            ID:      markID,
            Status:  req.Status,
            Column3: adminID,
        },
    )
    if err != nil {
        http.Error(w, "failed to update mark status", http.StatusInternalServerError)
        return
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusOK)

    if err := json.NewEncoder(w).Encode(mark); err != nil {
        return
    }
}

func(h *Apiconfig) UpdateMark(w http.ResponseWriter, r *http.Request){
	markId:=r.PathValue("id")
	 userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
    if !ok {
        http.Error(w, "unauthorized", http.StatusUnauthorized)
        return
    }
	markid,err:=uuid.Parse(markId)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	type request struct{
		Score string `json:"score"`
	}
	var req request
	err=json.NewDecoder(r.Body).Decode(&req)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}

	mark,err:=h.DB.UpdateMarkForTeacher(r.Context(),database.UpdateMarkForTeacherParams{
		Score: req.Score,
		MarkID: markid,
		UserID: userID,
	})
	if err != nil {
    http.Error(w, err.Error(), http.StatusInternalServerError)
    return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(mark)
}

func(h *Apiconfig) DeleteMark(w http.ResponseWriter, r *http.Request){
	markId:=r.PathValue("id")
	markid,err:=uuid.Parse(markId)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	err=h.DB.DeleteMark(r.Context(),markid)
	if err!=nil{
		http.Error(w,err.Error(),http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusNoContent)
}
	
