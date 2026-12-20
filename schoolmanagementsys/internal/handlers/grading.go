package handlers

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type gradingScale struct {
	ID               uuid.UUID `json:"id"`
	Code             string    `json:"code"`
	PerformanceLevel string    `json:"performanceLevel"`
	MinScore         int       `json:"minScore"`
	MaxScore         int       `json:"maxScore"`
	Points           int       `json:"points"`
}

type gradingScaleRequest struct {
	Code             string `json:"code"`
	PerformanceLevel string `json:"performanceLevel"`
	MinScore         int    `json:"minScore"`
	MaxScore         int    `json:"maxScore"`
	Points           int    `json:"points"`
}

func (h *Apiconfig) GetGradingScales(w http.ResponseWriter, r *http.Request) {
	items, err := loadGradingScales(r.Context(), h.DBConn, schoolID(r))
	if err != nil {
		http.Error(w, "could not load CBC grading scale", http.StatusInternalServerError)
		return
	}
	writeJSON(w, items)
}

func (h *Apiconfig) CreateGradingScale(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req gradingScaleRequest
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, "invalid grading level", http.StatusBadRequest)
		return
	}
	if err := validateGradingScale(req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.PerformanceLevel = strings.TrimSpace(req.PerformanceLevel)
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not save CBC grading level", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if err := lockAndCheckGradingRange(r.Context(), tx, school, req, nil); err != nil {
		writeGradingError(w, err)
		return
	}
	var item gradingScale
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO grading_scales(school_id, code, performance_level, min_score, max_score, points)
		VALUES($1,$2,$3,$4,$5,$6)
		RETURNING id, code, performance_level, min_score, max_score, points`,
		school, req.Code, req.PerformanceLevel, req.MinScore, req.MaxScore, req.Points,
	).Scan(&item.ID, &item.Code, &item.PerformanceLevel, &item.MinScore, &item.MaxScore, &item.Points)
	if err != nil {
		http.Error(w, "could not save CBC grading level; grade code may already exist", http.StatusConflict)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not save CBC grading level", http.StatusInternalServerError)
		return
	}
	writeJSONStatus(w, http.StatusCreated, item)
}

func (h *Apiconfig) UpdateGradingScale(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid grading level id", http.StatusBadRequest)
		return
	}
	var req gradingScaleRequest
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, "invalid grading level", http.StatusBadRequest)
		return
	}
	if err := validateGradingScale(req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.PerformanceLevel = strings.TrimSpace(req.PerformanceLevel)
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update CBC grading level", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if err := lockAndCheckGradingRange(r.Context(), tx, school, req, &id); err != nil {
		writeGradingError(w, err)
		return
	}
	var item gradingScale
	err = tx.QueryRowContext(r.Context(), `
		UPDATE grading_scales
		SET code=$3, performance_level=$4, min_score=$5, max_score=$6, points=$7
		WHERE id=$1 AND school_id=$2
		RETURNING id, code, performance_level, min_score, max_score, points`,
		id, school, req.Code, req.PerformanceLevel, req.MinScore, req.MaxScore, req.Points,
	).Scan(&item.ID, &item.Code, &item.PerformanceLevel, &item.MinScore, &item.MaxScore, &item.Points)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "grading level not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not update CBC grading level; grade code may already exist", http.StatusConflict)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not update CBC grading level", http.StatusInternalServerError)
		return
	}
	writeJSON(w, item)
}

func (h *Apiconfig) DeleteGradingScale(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid grading level id", http.StatusBadRequest)
		return
	}
	result, err := h.DBConn.ExecContext(r.Context(), `DELETE FROM grading_scales WHERE id=$1 AND school_id=$2`, id, school)
	if err != nil {
		http.Error(w, "could not delete CBC grading level", http.StatusInternalServerError)
		return
	}
	deleted, err := result.RowsAffected()
	if err != nil || deleted == 0 {
		http.Error(w, "grading level not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validateGradingScale(req gradingScaleRequest) error {
	req.Code = strings.TrimSpace(req.Code)
	req.PerformanceLevel = strings.TrimSpace(req.PerformanceLevel)
	if req.Code == "" || req.PerformanceLevel == "" {
		return errors.New("grade code and performance level are required")
	}
	if req.MinScore < 0 || req.MaxScore > 100 || req.MinScore > req.MaxScore {
		return errors.New("score range must be between 0 and 100, with minimum no greater than maximum")
	}
	if req.Points < 1 || req.Points > 8 {
		return errors.New("points must be between 1 and 8")
	}
	return nil
}

func loadGradingScales(ctx context.Context, db *sql.DB, schoolID uuid.UUID) ([]gradingScale, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, code, performance_level, min_score, max_score, points
		FROM grading_scales WHERE school_id = $1 ORDER BY min_score DESC, code`, schoolID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]gradingScale, 0)
	for rows.Next() {
		var item gradingScale
		if err := rows.Scan(&item.ID, &item.Code, &item.PerformanceLevel, &item.MinScore, &item.MaxScore, &item.Points); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func cbcGradeForScore(scales []gradingScale, score float64) (string, string, int) {
	score = math.Round(score)
	for _, scale := range scales {
		if score >= float64(scale.MinScore) && score <= float64(scale.MaxScore) {
			return scale.Code, scale.PerformanceLevel, scale.Points
		}
	}
	return "", "", 0
}

func lockAndCheckGradingRange(ctx context.Context, tx *sql.Tx, schoolID uuid.UUID, req gradingScaleRequest, excludeID *uuid.UUID) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('grading_scales'))`); err != nil {
		return err
	}
	var overlaps bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM grading_scales
			WHERE school_id = $4
			  AND ($3::uuid IS NULL OR id <> $3)
			  AND min_score <= $2 AND max_score >= $1
		)`, req.MinScore, req.MaxScore, excludeID, schoolID).Scan(&overlaps); err != nil {
		return err
	}
	if overlaps {
		return errors.New("score range overlaps another grading level")
	}
	return nil
}

func writeGradingError(w http.ResponseWriter, err error) {
	if strings.Contains(err.Error(), "overlaps") {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Error(w, "could not save CBC grading level", http.StatusInternalServerError)
}
