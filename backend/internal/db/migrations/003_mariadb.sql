CREATE TABLE IF NOT EXISTS blood_pressure_records (
    id           BIGINT AUTO_INCREMENT PRIMARY KEY,
    measured_at  DATETIME NOT NULL,
    systolic     INT NOT NULL,
    diastolic    INT NOT NULL,
    pulse        INT NOT NULL,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_bp_measured_at (measured_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
