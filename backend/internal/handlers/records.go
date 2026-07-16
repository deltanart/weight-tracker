package handlers

import (
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"time"

	"weight-tracker/internal/models"
)

type RecordHandler struct {
	DB      *sql.DB
	Dialect string
}

func NewRecordHandler(db *sql.DB, dialect string) *RecordHandler {
	return &RecordHandler{DB: db, Dialect: dialect}
}

func (h *RecordHandler) HandleAddRecord(w http.ResponseWriter, r *http.Request) {
	var input struct {
		WeightMeasurement float64  `json:"weight_measurement"`
		Height            *float64 `json:"height"`
		HipMeasurement    *float64 `json:"hip_measurement"`
		Gender            *string  `json:"gender"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.WeightMeasurement <= 0 || input.WeightMeasurement > 999.99 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "weight_measurement must be between 0 and 999.99"})
		return
	}
	if input.Height != nil && (*input.Height < 0 || *input.Height > 300) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "height must be between 0 and 300"})
		return
	}
	if input.HipMeasurement != nil && (*input.HipMeasurement < 0 || *input.HipMeasurement > 300) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "hip_measurement must be between 0 and 300"})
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

	now := time.Now().UTC().Truncate(time.Second)
	rec := models.WeightRecord{
		WeightDate:        now,
		WeightMeasurement: input.WeightMeasurement,
		WeightUnit:        "kg",
		CreatedAt:         now,
	}
	if input.Height != nil {
		rec.Height = sql.NullFloat64{Float64: *input.Height, Valid: true}
	}
	if input.HipMeasurement != nil {
		rec.HipMeasurement = sql.NullFloat64{Float64: *input.HipMeasurement, Valid: true}
	}
	if input.Gender != nil {
		rec.Gender = sql.NullString{String: *input.Gender, Valid: true}
	}

	result, err := h.DB.Exec(
		`INSERT INTO weight_records (weight_date, weight_measurement, weight_unit, height, hip_measurement, gender, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.WeightDate, rec.WeightMeasurement, rec.WeightUnit,
		rec.Height, rec.HipMeasurement, rec.Gender, rec.CreatedAt, rec.CreatedAt,
	)
	if err != nil {
		if models.IsDuplicateError(err, h.Dialect) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "A record for this date/time already exists."})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	id, _ := result.LastInsertId()
	rec.ID = id
	rec.ComputeBMIBRI()
	writeJSON(w, http.StatusCreated, rec.ToJSON())
}

func (h *RecordHandler) HandleGetRecords(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")

	now := time.Now().UTC()
	var cutoff time.Time
	switch filter {
	case "30days":
		cutoff = now.AddDate(0, 0, -30)
	case "3months":
		cutoff = now.AddDate(0, -3, 0)
	case "6months":
		cutoff = now.AddDate(0, -6, 0)
	case "1year":
		cutoff = now.AddDate(-1, 0, 0)
	case "3years":
		cutoff = now.AddDate(-3, 0, 0)
	case "5years":
		cutoff = now.AddDate(-5, 0, 0)
	}

	// To compute the trailing moving averages for the earliest records in the
	// filter window, we also need records from before the cutoff. The widest
	// window is the 30-day monthly average, so we look back 30 days. For the
	// "all" filter cutoff is zero, so we simply load everything.
	var lookback time.Time
	if !cutoff.IsZero() {
		lookback = cutoff.AddDate(0, 0, -30)
	}

	query := `SELECT id, weight_date, weight_measurement, weight_unit, height, hip_measurement, gender, created_at FROM weight_records`
	var args []interface{}
	if !lookback.IsZero() {
		query += " WHERE weight_date >= ?"
		args = append(args, lookback)
	}
	query += " ORDER BY weight_date ASC"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	allRecords, err := scanRecords(rows)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Trailing moving averages over the full set (including lookback rows).
	computeWeeklyAverage(allRecords)
	computeMonthlyAverage(allRecords)

	// Drop the lookback rows: only records inside the filter window are returned.
	// Their averages already account for the earlier (out-of-window) data.
	records := allRecords
	if !cutoff.IsZero() {
		idx := 0
		for idx < len(allRecords) && allRecords[idx].WeightDate.Before(cutoff) {
			idx++
		}
		records = allRecords[idx:]
	}

	for i := range records {
		records[i].ComputeBMIBRI()
	}

	type statsJSON struct {
		CurrentWeight float64 `json:"current_weight"`
		StartWeight   float64 `json:"start_weight"`
		Change        float64 `json:"change"`
		Count         int     `json:"count"`
	}
	var stats statsJSON
	if n := len(records); n > 0 {
		stats.StartWeight = records[0].WeightMeasurement
		stats.CurrentWeight = records[n-1].WeightMeasurement
		stats.Change = stats.CurrentWeight - stats.StartWeight
		stats.Count = n
	}

	jsonRecords := make([]models.WeightRecordJSON, len(records))
	for i, rec := range records {
		jsonRecords[i] = rec.ToJSON()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"records": jsonRecords,
		"stats":   stats,
	})
}

func (h *RecordHandler) HandleGetRecentRecords(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(
		`SELECT id, weight_date, weight_measurement, weight_unit, height, hip_measurement, gender, created_at FROM weight_records ORDER BY weight_date DESC LIMIT 5`,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	records, err := scanRecords(rows)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonRecords := make([]models.WeightRecordJSON, len(records))
	for i, rec := range records {
		rec.ComputeBMIBRI()
		jsonRecords[i] = rec.ToJSON()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"records": jsonRecords})
}

func (h *RecordHandler) HandleGetSettingsRecords(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(
		`SELECT id, weight_date, weight_measurement, weight_unit, height, hip_measurement, gender, created_at FROM weight_records ORDER BY weight_date DESC LIMIT 20`,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	records, err := scanRecords(rows)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonRecords := make([]models.WeightRecordJSON, len(records))
	for i, rec := range records {
		jsonRecords[i] = rec.ToJSON()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"records": jsonRecords})
}

// computeWeeklyAverage sets a trailing 7-day moving average on each record.
func computeWeeklyAverage(records []models.WeightRecord) {
	computeMovingAverage(records, 7, func(r *models.WeightRecord, avg *float64) {
		r.WeeklyAverage = avg
	})
}

// computeMonthlyAverage sets a trailing 30-day moving average on each record.
func computeMonthlyAverage(records []models.WeightRecord) {
	computeMovingAverage(records, 30, func(r *models.WeightRecord, avg *float64) {
		r.MonthlyAverage = avg
	})
}

// computeMovingAverage sets a trailing moving average over the preceding `days`
// on each record via the `set` callback. Records must be sorted by weight_date
// ascending. For each record it averages all records whose weight_date falls
// within the preceding window (inclusive of the record itself), so the line
// smooths short-term fluctuations.
func computeMovingAverage(records []models.WeightRecord, days int, set func(*models.WeightRecord, *float64)) {
	for i := range records {
		windowStart := records[i].WeightDate.AddDate(0, 0, -days)
		var sum float64
		var n int
		for j := i; j >= 0; j-- {
			if records[j].WeightDate.Before(windowStart) {
				break
			}
			sum += records[j].WeightMeasurement
			n++
		}
		if n > 0 {
			avg := math.Round(sum/float64(n)*10) / 10
			set(&records[i], &avg)
		}
	}
}

func scanRecords(rows *sql.Rows) ([]models.WeightRecord, error) {
	var records []models.WeightRecord
	for rows.Next() {
		var rec models.WeightRecord
		var weightDate, createdAt scanTime
		if err := rows.Scan(
			&rec.ID,
			&weightDate,
			&rec.WeightMeasurement,
			&rec.WeightUnit,
			&rec.Height,
			&rec.HipMeasurement,
			&rec.Gender,
			&createdAt,
		); err != nil {
			return nil, err
		}
		rec.WeightDate = weightDate.t
		rec.CreatedAt = createdAt.t
		records = append(records, rec)
	}
	return records, rows.Err()
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
