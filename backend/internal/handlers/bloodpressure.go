package handlers

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"weight-tracker/internal/models"
)

type BloodPressureHandler struct {
	DB      *sql.DB
	Dialect string
}

func NewBloodPressureHandler(db *sql.DB, dialect string) *BloodPressureHandler {
	return &BloodPressureHandler{DB: db, Dialect: dialect}
}

func (h *BloodPressureHandler) HandleAddRecord(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Systolic  int `json:"systolic"`
		Diastolic int `json:"diastolic"`
		Pulse     int `json:"pulse"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.Systolic <= 0 || input.Systolic > 400 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "systolic must be between 1 and 400"})
		return
	}
	if input.Diastolic <= 0 || input.Diastolic > 400 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "diastolic must be between 1 and 400"})
		return
	}
	if input.Pulse <= 0 || input.Pulse > 400 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "pulse must be between 1 and 400"})
		return
	}

	now := time.Now().UTC().Truncate(time.Second)
	rec := models.BloodPressureRecord{
		MeasuredAt: now,
		Systolic:   input.Systolic,
		Diastolic:  input.Diastolic,
		Pulse:      input.Pulse,
		CreatedAt:  now,
	}

	result, err := h.DB.Exec(
		`INSERT INTO blood_pressure_records (measured_at, systolic, diastolic, pulse, created_at) VALUES (?, ?, ?, ?, ?)`,
		rec.MeasuredAt, rec.Systolic, rec.Diastolic, rec.Pulse, rec.CreatedAt,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	id, _ := result.LastInsertId()
	rec.ID = id
	writeJSON(w, http.StatusCreated, rec.ToJSON())
}

func (h *BloodPressureHandler) HandleGetRecords(w http.ResponseWriter, r *http.Request) {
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
	}

	query := `SELECT id, measured_at, systolic, diastolic, pulse, created_at FROM blood_pressure_records`
	var args []interface{}
	if !cutoff.IsZero() {
		query += " WHERE measured_at >= ?"
		args = append(args, cutoff)
	}
	query += " ORDER BY measured_at ASC"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	records, err := scanBloodPressureRecords(rows)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	type statsJSON struct {
		LatestSystolic  int `json:"latest_systolic"`
		LatestDiastolic int `json:"latest_diastolic"`
		LatestPulse     int `json:"latest_pulse"`
		Count           int `json:"count"`
	}
	var stats statsJSON
	if n := len(records); n > 0 {
		last := records[n-1]
		stats.LatestSystolic = last.Systolic
		stats.LatestDiastolic = last.Diastolic
		stats.LatestPulse = last.Pulse
		stats.Count = n
	}

	jsonRecords := make([]models.BloodPressureRecordJSON, len(records))
	for i, rec := range records {
		jsonRecords[i] = rec.ToJSON()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"records": jsonRecords,
		"stats":   stats,
	})
}

// HandleImport accepts a CSV upload (multipart field "csv_file") with the
// German header "Datum,Uhrzeit,systolisch,diastolisch,Puls". Date and time are
// combined into a single measured_at timestamp. Unlike weight import there is
// no unique index on the date, so every valid row is inserted (no duplicate
// detection).
func (h *BloodPressureHandler) HandleImport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to parse form"})
		return
	}
	file, _, err := r.FormFile("csv_file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "csv_file field required"})
		return
	}
	defer file.Close()

	result := processBloodPressureCSV(file, h.DB)
	writeJSON(w, http.StatusOK, result)
}

func processBloodPressureCSV(r io.Reader, db *sql.DB) ImportResult {
	result := ImportResult{ErrorDetails: []string{}}

	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true // tolerate "Datum, Uhrzeit, ..." spacing
	header, err := reader.Read()
	if err != nil {
		result.Errors++
		result.ErrorDetails = append(result.ErrorDetails, "could not read CSV header")
		return result
	}

	expected := []string{"Datum", "Uhrzeit", "systolisch", "diastolisch", "Puls"}
	if !headerMatches(header, expected) {
		result.Errors++
		result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("invalid header: expected %v", expected))
		return result
	}

	now := time.Now().UTC().Truncate(time.Second)
	line := 1
	for {
		line++
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: parse error: %s", line, err))
			continue
		}
		if len(row) < 5 {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: expected 5 columns, got %d", line, len(row)))
			continue
		}

		measuredAt, err := parseGermanDateTime(row[0], row[1])
		if err != nil {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: invalid date/time %q %q", line, row[0], row[1]))
			continue
		}

		systolic, ok := parseBPValue(row[2])
		if !ok {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: invalid systolisch %q", line, row[2]))
			continue
		}
		diastolic, ok := parseBPValue(row[3])
		if !ok {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: invalid diastolisch %q", line, row[3]))
			continue
		}
		pulse, ok := parseBPValue(row[4])
		if !ok {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: invalid Puls %q", line, row[4]))
			continue
		}

		_, insertErr := db.Exec(
			`INSERT INTO blood_pressure_records (measured_at, systolic, diastolic, pulse, created_at) VALUES (?, ?, ?, ?, ?)`,
			measuredAt.UTC(), systolic, diastolic, pulse, now,
		)
		if insertErr != nil {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: %s", line, insertErr))
			continue
		}
		result.Imported++
	}

	return result
}

func headerMatches(header, expected []string) bool {
	if len(header) != len(expected) {
		return false
	}
	for i := range expected {
		if !strings.EqualFold(strings.TrimSpace(header[i]), expected[i]) {
			return false
		}
	}
	return true
}

func parseBPValue(s string) (int, bool) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v <= 0 || v > 400 {
		return 0, false
	}
	return v, true
}

// parseGermanDateTime combines a date and time column into one local-wall-clock
// timestamp. It accepts common German (DD.MM.YYYY) and ISO date forms, with the
// time as HH:MM or HH:MM:SS. The result is anchored to time.Local so display
// (which converts back to local) reproduces the entered wall-clock time.
func parseGermanDateTime(dateStr, timeStr string) (time.Time, error) {
	dateStr = strings.TrimSpace(dateStr)
	timeStr = strings.TrimSpace(timeStr)

	dateLayouts := []string{"02.01.2006", "2.1.2006", "2006-01-02", "02/01/2006"}
	timeLayouts := []string{"15:04:05", "15:04"}

	for _, dl := range dateLayouts {
		for _, tl := range timeLayouts {
			if t, err := time.ParseInLocation(dl+" "+tl, dateStr+" "+timeStr, time.Local); err == nil {
				return t.Truncate(time.Second), nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse date/time %q %q", dateStr, timeStr)
}

func (h *BloodPressureHandler) HandleDownloadTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="blood_pressure_import_template.csv"`)
	fmt.Fprintln(w, "Datum,Uhrzeit,systolisch,diastolisch,Puls")
	fmt.Fprintln(w, "02.01.2006,15:04,120,80,65")
	fmt.Fprintln(w, "03.01.2006,08:00,118,78,62")
}

func scanBloodPressureRecords(rows *sql.Rows) ([]models.BloodPressureRecord, error) {
	var records []models.BloodPressureRecord
	for rows.Next() {
		var rec models.BloodPressureRecord
		var measuredAt, createdAt scanTime
		if err := rows.Scan(
			&rec.ID,
			&measuredAt,
			&rec.Systolic,
			&rec.Diastolic,
			&rec.Pulse,
			&createdAt,
		); err != nil {
			return nil, err
		}
		rec.MeasuredAt = measuredAt.t
		rec.CreatedAt = createdAt.t
		records = append(records, rec)
	}
	return records, rows.Err()
}
