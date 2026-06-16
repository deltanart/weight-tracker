package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type ProfileHandler struct {
	DB      *sql.DB
	Dialect string
}

func NewProfileHandler(db *sql.DB, dialect string) *ProfileHandler {
	return &ProfileHandler{DB: db, Dialect: dialect}
}

type profileJSON struct {
	Height *float64 `json:"height"`
	Gender *string  `json:"gender"`
}

func (h *ProfileHandler) HandleGetProfile(w http.ResponseWriter, r *http.Request) {
	var height sql.NullFloat64
	var gender sql.NullString
	err := h.DB.QueryRow(`SELECT height, gender FROM profile WHERE id = 1`).Scan(&height, &gender)
	if err != nil && err != sql.ErrNoRows {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	out := profileJSON{}
	if height.Valid {
		out.Height = &height.Float64
	}
	if gender.Valid {
		out.Gender = &gender.String
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *ProfileHandler) HandleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	var input profileJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.Height != nil && (*input.Height < 0 || *input.Height > 300) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "height must be between 0 and 300"})
		return
	}
	if input.Gender != nil {
		switch *input.Gender {
		case "male", "female", "other":
		default:
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "gender must be male, female, or other"})
			return
		}
	}

	var height, gender interface{}
	if input.Height != nil {
		height = *input.Height
	}
	if input.Gender != nil {
		gender = *input.Gender
	}

	if _, err := h.DB.Exec(`UPDATE profile SET height = ?, gender = ? WHERE id = 1`, height, gender); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, input)
}
