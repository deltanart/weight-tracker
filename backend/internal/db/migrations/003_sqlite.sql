CREATE TABLE IF NOT EXISTS blood_pressure_records (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    measured_at  DATETIME NOT NULL,
    systolic     INTEGER NOT NULL,
    diastolic    INTEGER NOT NULL,
    pulse        INTEGER NOT NULL,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_bp_measured_at ON blood_pressure_records(measured_at)
