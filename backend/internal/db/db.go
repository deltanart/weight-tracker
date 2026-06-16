package db

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open returns a connected and migrated *sql.DB plus the dialect name ("sqlite" or "mariadb").
func Open() (*sql.DB, string, error) {
	dialect := os.Getenv("DB_CONNECTION")
	if dialect == "" {
		dialect = "sqlite"
	}

	var (
		db  *sql.DB
		err error
	)

	switch dialect {
	case "sqlite":
		dsn := os.Getenv("DB_DATABASE")
		if dsn == "" {
			dsn = "./weight.db"
		}
		db, err = sql.Open("sqlite", dsn)
	case "mariadb":
		user := os.Getenv("DB_USERNAME")
		pass := os.Getenv("DB_PASSWORD")
		host := os.Getenv("DB_HOST")
		port := os.Getenv("DB_PORT")
		dbName := os.Getenv("DB_DATABASE")
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&loc=UTC&charset=utf8mb4",
			user, pass, host, port, dbName)
		db, err = sql.Open("mysql", dsn)
	default:
		return nil, "", fmt.Errorf("unsupported DB_CONNECTION: %s", dialect)
	}

	if err != nil {
		return nil, "", fmt.Errorf("sql.Open: %w", err)
	}

	if err := migrate(db, dialect); err != nil {
		return nil, "", fmt.Errorf("migrate: %w", err)
	}

	return db, dialect, nil
}

func migrate(db *sql.DB, dialect string) error {
	var currentVersion int
	var v sql.NullInt64
	if err := db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&v); err == nil && v.Valid {
		currentVersion = int(v.Int64)
	}

	suffix := "_" + dialect + ".sql"
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return err
	}

	type mig struct {
		version int
		name    string
	}
	var pending []mig
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), suffix) {
			continue
		}
		var ver int
		fmt.Sscanf(e.Name(), "%d", &ver)
		if ver > currentVersion {
			pending = append(pending, mig{ver, e.Name()})
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].version < pending[j].version })

	for _, m := range pending {
		content, err := fs.ReadFile(migrationsFS, "migrations/"+m.name)
		if err != nil {
			return err
		}

		tx, err := db.Begin()
		if err != nil {
			return err
		}

		for _, stmt := range splitSQL(string(content)) {
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %s: %w", m.name, err)
			}
		}

		if _, err := tx.Exec("INSERT INTO schema_migrations(version) VALUES (?)", m.version); err != nil {
			tx.Rollback()
			return fmt.Errorf("recording migration %s: %w", m.name, err)
		}

		if err := tx.Commit(); err != nil {
			return err
		}
	}

	return nil
}

func splitSQL(s string) []string {
	var stmts []string
	for _, part := range strings.Split(s, ";") {
		if stmt := strings.TrimSpace(part); stmt != "" {
			stmts = append(stmts, stmt)
		}
	}
	return stmts
}
