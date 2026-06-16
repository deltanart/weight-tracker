package handlers

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"weight-tracker/internal/models"
)

type ImportHandler struct {
	DB      *sql.DB
	Dialect string
}

func NewImportHandler(db *sql.DB, dialect string) *ImportHandler {
	return &ImportHandler{DB: db, Dialect: dialect}
}

type ImportResult struct {
	Imported     int      `json:"imported"`
	Duplicates   int      `json:"duplicates"`
	Errors       int      `json:"errors"`
	ErrorDetails []string `json:"error_details"`
}

func (h *ImportHandler) HandleImport(w http.ResponseWriter, r *http.Request) {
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

	result := processCSV(file, h.DB, h.Dialect)
	writeJSON(w, http.StatusOK, result)
}

func processCSV(r io.Reader, db *sql.DB, dialect string) ImportResult {
	result := ImportResult{ErrorDetails: []string{}}

	reader := csv.NewReader(r)
	header, err := reader.Read()
	if err != nil {
		result.Errors++
		result.ErrorDetails = append(result.ErrorDetails, "could not read CSV header")
		return result
	}

	expected := []string{"Weight Date", "Weight Measurement", "Weight Unit"}
	if len(header) != 3 || header[0] != expected[0] || header[1] != expected[1] || header[2] != expected[2] {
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
		if len(row) < 3 {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: expected 3 columns, got %d", line, len(row)))
			continue
		}

		weightDate, err := parseCSVDate(row[0])
		if err != nil {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: invalid date %q", line, row[0]))
			continue
		}

		weightMeasurement, err := strconv.ParseFloat(row[1], 64)
		if err != nil || weightMeasurement <= 0 || weightMeasurement > 999.99 {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: invalid weight_measurement %q", line, row[1]))
			continue
		}

		unit := row[2]
		if unit == "" {
			result.Errors++
			result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: weight_unit is empty", line))
			continue
		}

		_, insertErr := db.Exec(
			`INSERT INTO weight_records (weight_date, weight_measurement, weight_unit, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			weightDate.UTC(), weightMeasurement, unit, now, now,
		)
		if insertErr != nil {
			if models.IsDuplicateError(insertErr, dialect) {
				result.Duplicates++
			} else {
				result.Errors++
				result.ErrorDetails = append(result.ErrorDetails, fmt.Sprintf("Line %d: %s", line, insertErr))
			}
			continue
		}
		result.Imported++
	}

	return result
}

func parseCSVDate(s string) (time.Time, error) {
	for _, f := range []string{time.RFC3339, "2006-01-02T15:04:05.000Z", "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(f, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse date %q", s)
}

func (h *ImportHandler) HandleDownloadTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="weight_import_template.csv"`)
	fmt.Fprintln(w, "Weight Date,Weight Measurement,Weight Unit")
	fmt.Fprintln(w, "2006-01-02T15:04:05Z,75.5,kg")
	fmt.Fprintln(w, "2006-01-03T08:00:00Z,75.2,kg")
}
