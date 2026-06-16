CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS weight_records (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    weight_date         DATETIME NOT NULL,
    weight_measurement  DECIMAL(8,2) NOT NULL,
    weight_unit         VARCHAR(10) NOT NULL,
    height              DECIMAL(5,2) NULL,
    hip_measurement     DECIMAL(5,2) NULL,
    gender              VARCHAR(10) NULL,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_weight_date ON weight_records(weight_date)
