CREATE TABLE IF NOT EXISTS profile (
    id      INTEGER PRIMARY KEY,
    height  DECIMAL(5,2) NULL,
    gender  VARCHAR(10) NULL
);
INSERT INTO profile (id) VALUES (1)
