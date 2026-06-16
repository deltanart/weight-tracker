package models

import "time"

type BloodPressureRecord struct {
	ID         int64
	MeasuredAt time.Time
	Systolic   int
	Diastolic  int
	Pulse      int
	CreatedAt  time.Time
}

type BloodPressureRecordJSON struct {
	ID         int64  `json:"id"`
	MeasuredAt string `json:"measured_at"`
	Systolic   int    `json:"systolic"`
	Diastolic  int    `json:"diastolic"`
	Pulse      int    `json:"pulse"`
	CreatedAt  string `json:"created_at"`
}

func (r *BloodPressureRecord) ToJSON() BloodPressureRecordJSON {
	return BloodPressureRecordJSON{
		ID:         r.ID,
		MeasuredAt: r.MeasuredAt.UTC().Format(time.RFC3339),
		Systolic:   r.Systolic,
		Diastolic:  r.Diastolic,
		Pulse:      r.Pulse,
		CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
