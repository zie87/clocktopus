package calc

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"time"
)

type Schedule struct {
	Mon int
	Tue int
	Wed int
	Thu int
	Fri int
	Sat int
	Sun int
}

func (s Schedule) ExpectedForWeekday(w time.Weekday) int {
	switch w {
	case time.Monday:
		return s.Mon
	case time.Tuesday:
		return s.Tue
	case time.Wednesday:
		return s.Wed
	case time.Thursday:
		return s.Thu
	case time.Friday:
		return s.Fri
	case time.Saturday:
		return s.Sat
	default:
		return s.Sun
	}
}

type DaySummary struct {
	Date         string
	WorkedMin    int
	ExpectedMin  int
	AbsenceMin   int
	DeltaMin     int
	BalanceMin   int
	AbsenceKinds []string
	HasOpen      bool
	HasComment   bool
}

func LoadSchedule(ctx context.Context, db *sql.DB) (Schedule, error) {
	keys := []string{
		"schedule.mon", "schedule.tue", "schedule.wed", "schedule.thu",
		"schedule.fri", "schedule.sat", "schedule.sun",
	}
	vals := make(map[string]int)
	for _, k := range keys {
		var v string
		if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, k).Scan(&v); err != nil {
			return Schedule{}, err
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return Schedule{}, fmt.Errorf("invalid %s=%q: %w", k, v, err)
		}
		vals[k] = n
	}
	return Schedule{
		Mon: vals["schedule.mon"],
		Tue: vals["schedule.tue"],
		Wed: vals["schedule.wed"],
		Thu: vals["schedule.thu"],
		Fri: vals["schedule.fri"],
		Sat: vals["schedule.sat"],
		Sun: vals["schedule.sun"],
	}, nil
}

func LoadTrackingStart(ctx context.Context, db *sql.DB) (string, error) {
	var v string
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='tracking.start_date'`).Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

func LoadInitialBalance(ctx context.Context, db *sql.DB) (int, error) {
	var v string
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='balance.initial_minutes'`).Scan(&v); err != nil {
		return 0, err
	}
	return strconv.Atoi(v)
}

func LoadLeaveCarryover(ctx context.Context, db *sql.DB) (int, error) {
	var v string
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='leave.carryover_minutes'`).Scan(&v); err != nil {
		return 0, err
	}
	return strconv.Atoi(v)
}

func LoadLeaveAllowance(ctx context.Context, db *sql.DB) (int, error) {
	var v string
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='leave.allowance_minutes'`).Scan(&v); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func WeekStart(d time.Time) time.Time {
	wd := int(d.Weekday())
	// Monday-based week (EU)
	shift := (wd + 6) % 7 // Mon=0 ... Sun=6
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location()).AddDate(0, 0, -shift)
}

func MonthRange(d time.Time) (time.Time, time.Time) {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, d.Location())
	next := first.AddDate(0, 1, 0)
	last := next.AddDate(0, 0, -1)
	return first, last
}

func DaysInclusive(start, end time.Time) []time.Time {
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())
	end = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
	var out []time.Time
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}

func Summaries(
	ctx context.Context,
	db *sql.DB,
	loc *time.Location,
	schedule Schedule,
	from, to time.Time,
	balanceFrom time.Time,
	initialBalanceMin int,
) ([]DaySummary, error) {

	loadFrom := balanceFrom.In(loc).Format("2006-01-02")
	loadTo := to.In(loc).Format("2006-01-02")

	// worked minutes per date (closed only)
	worked := map[string]int{}
	hasComment := map[string]bool{}
	open := map[string]bool{}

	rows, err := db.QueryContext(ctx, `
		SELECT date,
		       SUM(CASE WHEN end_ts IS NOT NULL THEN (end_ts - start_ts) ELSE 0 END) / 60 as minutes,
		       SUM(CASE WHEN comment IS NOT NULL AND comment != '' THEN 1 ELSE 0 END) as comment_count,
		       SUM(CASE WHEN end_ts IS NULL THEN 1 ELSE 0 END) as open_count
		FROM time_entries
		WHERE kind='work' AND date >= ? AND date <= ?
		GROUP BY date
	`, loadFrom, loadTo)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var date string
		var min, cc, oc int
		if err := rows.Scan(&date, &min, &cc, &oc); err != nil {
			_ = rows.Close()
			return nil, err
		}
		worked[date] = min
		hasComment[date] = cc > 0
		open[date] = oc > 0
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	// absences per date
	absMin := map[string]int{}
	absKinds := map[string]map[string]bool{}

	arows, err := db.QueryContext(ctx, `
		SELECT date, kind, SUM(minutes)
		FROM absences
		WHERE date >= ? AND date <= ?
		GROUP BY date, kind
	`, loadFrom, loadTo)
	if err != nil {
		return nil, err
	}
	for arows.Next() {
		var date, kind string
		var min int
		if err := arows.Scan(&date, &kind, &min); err != nil {
			_ = arows.Close()
			return nil, err
		}
		absMin[date] += min
		if absKinds[date] == nil {
			absKinds[date] = map[string]bool{}
		}
		absKinds[date][kind] = true
	}
	if err := arows.Close(); err != nil {
		return nil, err
	}

	wantFrom := from.In(loc)
	wantTo := to.In(loc)

	allDays := DaysInclusive(balanceFrom.In(loc), wantTo)

	balance := initialBalanceMin
	outMap := map[string]DaySummary{}

	for _, day := range allDays {
		date := day.Format("2006-01-02")
		exp := schedule.ExpectedForWeekday(day.Weekday())

		am := absMin[date]
		if am > exp {
			am = exp
		}
		expAdj := exp - am
		if expAdj < 0 {
			expAdj = 0
		}

		wm := worked[date]
		delta := wm - expAdj
		balance += delta

		if !day.Before(wantFrom) && !day.After(wantTo) {
			var kinds []string
			for k := range absKinds[date] {
				kinds = append(kinds, k)
			}
			sort.Strings(kinds)
			outMap[date] = DaySummary{
				Date:         date,
				WorkedMin:    wm,
				ExpectedMin:  expAdj,
				AbsenceMin:   am,
				DeltaMin:     delta,
				BalanceMin:   balance,
				AbsenceKinds: kinds,
				HasOpen:      open[date],
				HasComment:   hasComment[date],
			}
		}
	}

	var out []DaySummary
	for _, day := range DaysInclusive(wantFrom, wantTo) {
		date := day.Format("2006-01-02")
		ds, ok := outMap[date]
		if !ok {
			exp := schedule.ExpectedForWeekday(day.Weekday())
			ds = DaySummary{Date: date, ExpectedMin: exp, BalanceMin: balance}
		}
		out = append(out, ds)
	}
	return out, nil
}

func YTDRange(now time.Time) (time.Time, time.Time) {
	start := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location())
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return start, end
}

func FormatMinutes(min int) string {
	sign := ""
	if min < 0 {
		sign = "-"
		min = -min
	}
	h := min / 60
	m := min % 60
	return fmt.Sprintf("%s%d:%02d", sign, h, m)
}

func FormatMinutesSigned(min int) string {
	if min > 0 {
		return "+" + FormatMinutes(min)
	}
	return FormatMinutes(min)
}
