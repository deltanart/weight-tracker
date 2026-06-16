CREATE TABLE IF NOT EXISTS profile (
    id      INT PRIMARY KEY,
    height  DECIMAL(5,2) NULL,
    gender  ENUM('male','female','other') NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO profile (id) VALUES (1)
