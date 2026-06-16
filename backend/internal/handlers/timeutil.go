package handlers

import (
	"fmt"
	"time"
)

// scanTime implements sql.Scanner for time.Time, handling both native time.Time
// (MariaDB with parseTime=true) and string values (modernc.org/sqlite).
type scanTime struct{ t time.Time }

func (s *scanTime) Scan(src interface{}) error {
	switch v := src.(type) {
	case nil:
		s.t = time.Time{}
	case time.Time:
		s.t = v.UTC()
	case string:
		t, err := parseDBTime(v)
		if err != nil {
			return err
		}
		s.t = t
	case []byte:
		t, err := parseDBTime(string(v))
		if err != nil {
			return err
		}
		s.t = t
	default:
		return fmt.Errorf("cannot scan %T into time.Time", src)
	}
	return nil
}

var dbTimeFormats = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05Z",
	"2006-01-02 15:04:05",
}

func parseDBTime(s string) (time.Time, error) {
	for _, f := range dbTimeFormats {
		if t, err := time.Parse(f, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse DB time %q", s)
}
