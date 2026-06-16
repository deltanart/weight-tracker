package models

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type WeightRecord struct {
	ID                int64
	WeightDate        time.Time
	WeightMeasurement float64
	WeightUnit        string
	Height            sql.NullFloat64
	HipMeasurement    sql.NullFloat64
	Gender            sql.NullString
	CreatedAt         time.Time
	BMI               *float64 // computed, not stored
	BRI               *float64 // computed, not stored
	WeeklyAverage     *float64 // computed (trailing 7-day moving average), not stored
	MonthlyAverage    *float64 // computed (trailing 30-day moving average), not stored
}

type WeightRecordJSON struct {
	ID                int64    `json:"id"`
	WeightDate        string   `json:"weight_date"`
	WeightMeasurement float64  `json:"weight_measurement"`
	WeightUnit        string   `json:"weight_unit"`
	Height            *float64 `json:"height"`
	HipMeasurement    *float64 `json:"hip_measurement"`
	Gender            *string  `json:"gender"`
	CreatedAt         string   `json:"created_at"`
	BMI               *float64 `json:"bmi"`
	BRI               *float64 `json:"bri"`
	WeeklyAverage     *float64 `json:"weekly_average"`
	MonthlyAverage    *float64 `json:"monthly_average"`
}

func (r *WeightRecord) ComputeBMIBRI() {
	if r.Height.Valid && r.Height.Float64 > 0 {
		h := r.Height.Float64 / 100
		bmi := math.Round(r.WeightMeasurement/(h*h)*10) / 10
		r.BMI = &bmi
	}
	if r.HipMeasurement.Valid && r.HipMeasurement.Float64 > 0 &&
		r.Height.Valid && r.Height.Float64 > 0 {
		waistM := r.HipMeasurement.Float64 / 100
		heightM := r.Height.Float64 / 100
		waistRadius := waistM / (2 * math.Pi)
		halfHeight := 0.5 * heightM
		ratio := (waistRadius * waistRadius) / (halfHeight * halfHeight)
		bri := math.Round((364.2-365.5*math.Sqrt(1-ratio))*10) / 10
		r.BRI = &bri
	}
}

func (r *WeightRecord) ToJSON() WeightRecordJSON {
	j := WeightRecordJSON{
		ID:                r.ID,
		WeightDate:        r.WeightDate.UTC().Format(time.RFC3339),
		WeightMeasurement: r.WeightMeasurement,
		WeightUnit:        r.WeightUnit,
		CreatedAt:         r.CreatedAt.UTC().Format(time.RFC3339),
		BMI:               r.BMI,
		BRI:               r.BRI,
		WeeklyAverage:     r.WeeklyAverage,
		MonthlyAverage:    r.MonthlyAverage,
	}
	if r.Height.Valid {
		j.Height = &r.Height.Float64
	}
	if r.HipMeasurement.Valid {
		j.HipMeasurement = &r.HipMeasurement.Float64
	}
	if r.Gender.Valid {
		j.Gender = &r.Gender.String
	}
	return j
}

func IsDuplicateError(err error, dialect string) bool {
	if err == nil {
		return false
	}
	switch dialect {
	case "mariadb":
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) {
			return mysqlErr.Number == 1062
		}
	case "sqlite":
		return strings.Contains(err.Error(), "UNIQUE constraint failed")
	}
	return false
}
