CREATE TABLE IF NOT EXISTS schema_migrations (
    version INT PRIMARY KEY,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS weight_records (
    id                  BIGINT AUTO_INCREMENT PRIMARY KEY,
    weight_date         DATETIME NOT NULL,
    weight_measurement  DECIMAL(8,2) NOT NULL,
    weight_unit         VARCHAR(10) NOT NULL,
    height              DECIMAL(5,2) NULL,
    hip_measurement     DECIMAL(5,2) NULL,
    gender              ENUM('male','female','other') NULL,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uq_weight_date (weight_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
