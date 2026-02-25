package store

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

type Store struct {
	DB  *sql.DB
	Loc *time.Location
}

func New(db *sql.DB, loc *time.Location) *Store {
	return &Store{DB: db, Loc: loc}
}

func (s *Store) Migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS time_entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			date TEXT NOT NULL,              -- local date YYYY-MM-DD
			start_ts INTEGER NOT NULL,        -- unix seconds UTC
			end_ts INTEGER,                  -- unix seconds UTC (NULL = open)
			kind TEXT NOT NULL DEFAULT 'work',-- work|break
			tag TEXT,
			comment TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_time_entries_date ON time_entries(date);`,
		`CREATE INDEX IF NOT EXISTS idx_time_entries_open ON time_entries(end_ts);`,

		`CREATE TABLE IF NOT EXISTS absences (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			date TEXT NOT NULL,               -- local date YYYY-MM-DD
			kind TEXT NOT NULL,               -- vacation|sick|public_holiday|other
			minutes INTEGER NOT NULL,
			note TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_absences_date ON absences(date);`,
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, st := range stmts {
		if _, err := tx.ExecContext(ctx, st); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	// Defaults
	now := time.Now().Unix()
	week_min := int(41.25 * 60)
	day_min := week_min / 5
	leave_days := 25
	leave_min := day_min * leave_days
	defaults := map[string]string{
		"schedule.mon": strconv.Itoa(day_min),
		"schedule.tue": strconv.Itoa(day_min),
		"schedule.wed": strconv.Itoa(day_min),
		"schedule.thu": strconv.Itoa(day_min),
		"schedule.fri": strconv.Itoa(day_min),
		"schedule.sat": "0",
		"schedule.sun": "0",

		"balance.initial_minutes": "0",

		"leave.carryover_minutes": "0",
		"leave.allowance_minutes": strconv.Itoa(leave_min),

		// Start tracking from today by default
		"tracking.start_date": time.Now().In(s.Loc).Format("2006-01-02"),

		"timezone": s.Loc.String(),
	}

	for k, v := range defaults {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO settings(key, value) VALUES (?, ?)`, k, v); err != nil {
			return fmt.Errorf("insert default setting %s: %w", k, err)
		}
	}

	// Touch updated_at for newly created db (optional)
	_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO settings(key, value) VALUES ('meta.created_at', ?)`, fmt.Sprintf("%d", now))

	return tx.Commit()
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return "", err
	}
	return v, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO settings(key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func ReadDateFromStdin(r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	if !sc.Scan() {
		if sc.Err() != nil {
			return "", sc.Err()
		}
		return "", errors.New("no stdin input")
	}
	line := strings.TrimSpace(sc.Text())
	if line == "" {
		return "", errors.New("empty stdin input")
	}
	// first token
	fields := strings.Fields(line)
	return fields[0], nil
}

func ParseDateArg(dateArg string, loc *time.Location) (string, error) {
	if dateArg == "" {
		return time.Now().In(loc).Format("2006-01-02"), nil
	}
	if dateArg == "-" {
		d, err := ReadDateFromStdin(os.Stdin)
		if err != nil {
			return "", err
		}
		dateArg = d
	}

	// Accept YYYY-MM-DD or YYYYMMDD
	if len(dateArg) == 8 && strings.IndexByte(dateArg, '-') < 0 {
		t, err := time.ParseInLocation("20060102", dateArg, loc)
		if err != nil {
			return "", fmt.Errorf("parse date %q: %w", dateArg, err)
		}
		return t.Format("2006-01-02"), nil
	}

	t, err := time.ParseInLocation("2006-01-02", dateArg, loc)
	if err != nil {
		return "", fmt.Errorf("parse date %q: %w", dateArg, err)
	}
	return t.Format("2006-01-02"), nil
}

func ParseTimeOnDate(dateYYYYMMDD, hhmm string, loc *time.Location) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", dateYYYYMMDD, loc)
	if err != nil {
		return time.Time{}, err
	}
	tt, err := time.Parse("15:04", hhmm)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse time %q (HH:MM): %w", hhmm, err)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), tt.Hour(), tt.Minute(), 0, 0, loc), nil
}

type TimeEntry struct {
	ID      int64
	Date    string
	StartTS int64
	EndTS   sql.NullInt64
	Kind    string
	Tag     sql.NullString
	Comment sql.NullString
}

func (s *Store) HasOpenWorkEntry(ctx context.Context) (bool, *TimeEntry, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, date, start_ts, end_ts, kind, tag, comment
		FROM time_entries
		WHERE kind='work' AND end_ts IS NULL
		ORDER BY start_ts DESC
		LIMIT 1`)
	var e TimeEntry
	err := row.Scan(&e.ID, &e.Date, &e.StartTS, &e.EndTS, &e.Kind, &e.Tag, &e.Comment)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return true, &e, nil
}

func (s *Store) InsertWorkEntry(ctx context.Context, date string, startTS, endTS *int64, tag, comment string) (int64, error) {
	now := time.Now().Unix()
	var res sql.Result
	var err error
	if endTS == nil {
		res, err = s.DB.ExecContext(ctx, `
			INSERT INTO time_entries(date, start_ts, end_ts, kind, tag, comment, created_at, updated_at)
			VALUES (?, ?, NULL, 'work', NULLIF(?,''), NULLIF(?,''), ?, ?)`,
			date, startTS, tag, comment, now, now)
	} else {
		res, err = s.DB.ExecContext(ctx, `
			INSERT INTO time_entries(date, start_ts, end_ts, kind, tag, comment, created_at, updated_at)
			VALUES (?, ?, ?, 'work', NULLIF(?,''), NULLIF(?,''), ?, ?)`,
			date, startTS, *endTS, tag, comment, now, now)
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) CloseOpenEntry(ctx context.Context, endTS int64) (int64, error) {
	ok, e, err := s.HasOpenWorkEntry(ctx)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("no open work entry")
	}
	if endTS <= e.StartTS {
		return 0, fmt.Errorf("end time must be after start time (start=%d end=%d)", e.StartTS, endTS)
	}
	now := time.Now().Unix()
	_, err = s.DB.ExecContext(ctx, `UPDATE time_entries SET end_ts=?, updated_at=? WHERE id=?`, endTS, now, e.ID)
	if err != nil {
		return 0, err
	}
	return e.ID, nil
}

func (s *Store) InsertAbsence(ctx context.Context, date, kind string, minutes int, note string) (int64, error) {
	now := time.Now().Unix()
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO absences(date, kind, minutes, note, created_at, updated_at)
		VALUES (?, ?, ?, NULLIF(?,''), ?, ?)`,
		date, kind, minutes, note, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListEntriesByDate(ctx context.Context, date string) ([]TimeEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, date, start_ts, end_ts, kind, tag, comment
		FROM time_entries
		WHERE date=?
		ORDER BY start_ts ASC`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TimeEntry
	for rows.Next() {
		var e TimeEntry
		if err := rows.Scan(&e.ID, &e.Date, &e.StartTS, &e.EndTS, &e.Kind, &e.Tag, &e.Comment); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
