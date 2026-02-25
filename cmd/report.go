package cmd

import (
	"fmt"
	"strings"
	"strconv"
	"time"

	"clocktopus/internal/calc"
	"clocktopus/internal/store"
	"github.com/spf13/cobra"
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Reports (day/week/month)",
}

var (
	repDate string
)

var reportDayCmd = &cobra.Command{
	Use:   "day",
	Short: "Show blocks + totals for a day",
	RunE: func(cmd *cobra.Command, args []string) error {
		date, err := store.ParseDateArg(repDate, g.app.Loc)
		if err != nil {
			return err
		}
		entries, err := g.store.ListEntriesByDate(g.ctx, date)
		if err != nil {
			return err
		}

		sched, err := calc.LoadSchedule(g.ctx, g.app.DB)
		if err != nil {
			return err
		}

		dayT, _ := time.ParseInLocation("2006-01-02", date, g.app.Loc)
		exp := sched.ExpectedForWeekday(dayT.Weekday())

		fmt.Printf("%s  expected=%s\n", date, calc.FormatMinutes(exp))
		if len(entries) == 0 {
			fmt.Println("(no entries)")
			return nil
		}
		total := 0
		for _, e := range entries {
			st := time.Unix(e.StartTS, 0).In(g.app.Loc)
			line := fmt.Sprintf("  #%d %s", e.ID, st.Format("15:04"))
			if e.EndTS.Valid {
				en := time.Unix(e.EndTS.Int64, 0).In(g.app.Loc)
				dur := int(en.Sub(st).Minutes())
				total += dur
				line += fmt.Sprintf("-%s  %s", en.Format("15:04"), calc.FormatMinutes(dur))
			} else {
				line += "  (open)"
			}
			if e.Tag.Valid && e.Tag.String != "" {
				line += "  [" + e.Tag.String + "]"
			}
			if e.Comment.Valid && strings.TrimSpace(e.Comment.String) != "" {
				line += "  // " + e.Comment.String
			}
			fmt.Println(line)
		}
		fmt.Printf("worked=%s  delta=%s\n", calc.FormatMinutes(total), calc.FormatMinutesSigned(total-exp))
		return nil
	},
}

var reportWeekCmd = &cobra.Command{
	Use:   "week",
	Short: "Weekly table (Mon-Sun)",
	RunE: func(cmd *cobra.Command, args []string) error {
		dateStr, err := store.ParseDateArg(repDate, g.app.Loc)
		if err != nil {
			return err
		}
		d, err := time.ParseInLocation("2006-01-02", dateStr, g.app.Loc)
		if err != nil {
			return err
		}

		sched, err := calc.LoadSchedule(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		trStartStr, err := calc.LoadTrackingStart(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		trStart, err := time.ParseInLocation("2006-01-02", trStartStr, g.app.Loc)
		if err != nil {
			return err
		}

		ws := calc.WeekStart(d)
		we := ws.AddDate(0, 0, 6)

		initialBal, _ := calc.LoadInitialBalance(g.ctx, g.app.DB)

		sum, err := calc.Summaries(g.ctx, g.app.DB, g.app.Loc, sched, ws, we, trStart, initialBal)
		if err != nil {
			return err
		}

		fmt.Printf("Week %s..%s\n", ws.Format("2006-01-02"), we.Format("2006-01-02"))
		fmt.Printf("DATE        WORKED  EXPECT  DELTA   BALANCE  ABSENCE  NOTES\n")
		for _, s := range sum {
			abs := ""
			if len(s.AbsenceKinds) > 0 {
				abs = strings.Join(s.AbsenceKinds, ",")
			}
			notes := ""
			if s.HasOpen {
				notes += "open "
			}
			if s.HasComment {
				notes += "comment "
			}
			fmt.Printf("%s  %6s  %6s  %6s  %7s  %6s  %s\n",
				s.Date,
				calc.FormatMinutes(s.WorkedMin),
				calc.FormatMinutes(s.ExpectedMin),
				calc.FormatMinutesSigned(s.DeltaMin),
				calc.FormatMinutesSigned(s.BalanceMin),
				calc.FormatMinutes(s.AbsenceMin),
				strings.TrimSpace(notes+" "+abs),
			)
		}
		return nil
	},
}

var reportMonthCmd = &cobra.Command{
	Use:   "month",
	Short: "Monthly table",
	RunE: func(cmd *cobra.Command, args []string) error {
		dateStr, err := store.ParseDateArg(repDate, g.app.Loc)
		if err != nil {
			return err
		}
		d, err := time.ParseInLocation("2006-01-02", dateStr, g.app.Loc)
		if err != nil {
			return err
		}
		sched, err := calc.LoadSchedule(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		trStartStr, err := calc.LoadTrackingStart(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		trStart, err := time.ParseInLocation("2006-01-02", trStartStr, g.app.Loc)
		if err != nil {
			return err
		}

		ms, me := calc.MonthRange(d)


		initialBal, _ := calc.LoadInitialBalance(g.ctx, g.app.DB)

		sum, err := calc.Summaries(g.ctx, g.app.DB, g.app.Loc, sched, ms, me, trStart, initialBal)
		if err != nil {
			return err
		}

		fmt.Printf("Month %s\n", ms.Format("2006-01"))
		fmt.Printf("DATE        WORKED  EXPECT  DELTA   BALANCE  ABSENCE\n")
		for _, s := range sum {
			abs := ""
			if len(s.AbsenceKinds) > 0 {
				abs = strings.Join(s.AbsenceKinds, ",")
			}
			fmt.Printf("%s  %6s  %6s  %6s  %7s  %6s  %s\n",
				s.Date,
				calc.FormatMinutes(s.WorkedMin),
				calc.FormatMinutes(s.ExpectedMin),
				calc.FormatMinutesSigned(s.DeltaMin),
				calc.FormatMinutesSigned(s.BalanceMin),
				calc.FormatMinutes(s.AbsenceMin),
				abs,
			)
		}
		return nil
	},
}

var repYear int

var reportYearCmd = &cobra.Command{
	Use:   "year",
	Short: "Yearly report (monthly breakdown)",
	RunE: func(cmd *cobra.Command, args []string) error {
		year := repYear
		if year == 0 {
			dateStr, err := store.ParseDateArg(repDate, g.app.Loc)
			if err != nil {
				return err
			}
			d, err := time.ParseInLocation("2006-01-02", dateStr, g.app.Loc)
			if err != nil {
				return err
			}
			year = d.Year()
		}

		sched, err := calc.LoadSchedule(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		trStartStr, err := calc.LoadTrackingStart(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		trStart, err := time.ParseInLocation("2006-01-02", trStartStr, g.app.Loc)
		if err != nil {
			return err
		}
		initialBal, err := calc.LoadInitialBalance(g.ctx, g.app.DB)
		if err != nil {
			return err
		}

		ys := time.Date(year, 1, 1, 0, 0, 0, 0, g.app.Loc)
		ye := time.Date(year, 12, 31, 0, 0, 0, 0, g.app.Loc)

		sum, err := calc.Summaries(g.ctx, g.app.DB, g.app.Loc, sched, ys, ye, trStart, initialBal)
		if err != nil {
			return err
		}

		type agg struct {
			worked   int
			expected int
			delta    int
			balEnd   int
		}
		months := make(map[int]*agg)
		for _, d := range sum {
			m, _ := strconv.Atoi(d.Date[5:7]) // MM
			a := months[m]
			if a == nil {
				a = &agg{}
				months[m] = a
			}
			a.worked += d.WorkedMin
			a.expected += d.ExpectedMin
			a.delta += d.DeltaMin
			a.balEnd = d.BalanceMin
		}

		// Vacation used per month
		vacByMonth := map[int]int{}
		vrows, err := g.app.DB.QueryContext(g.ctx, `
			SELECT CAST(substr(date,6,2) AS INTEGER) AS m, COALESCE(SUM(minutes),0)
			FROM absences
			WHERE kind='vacation' AND date >= ? AND date <= ?
			GROUP BY m
		`, ys.Format("2006-01-02"), ye.Format("2006-01-02"))
		if err != nil {
			return err
		}
		for vrows.Next() {
			var m, min int
			if err := vrows.Scan(&m, &min); err != nil {
				_ = vrows.Close()
				return err
			}
			vacByMonth[m] = min
		}
		if err := vrows.Close(); err != nil {
			return err
		}

		allow, err := calc.LoadLeaveAllowance(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		carry, err := calc.LoadLeaveCarryover(g.ctx, g.app.DB)
		if err != nil {
			return err
		}

		// Total vacation used in year
		var vacUsed int
		if err := g.app.DB.QueryRowContext(g.ctx, `
			SELECT COALESCE(SUM(minutes),0)
			FROM absences
			WHERE kind='vacation' AND date >= ? AND date <= ?
		`, ys.Format("2006-01-02"), ye.Format("2006-01-02")).Scan(&vacUsed); err != nil {
			return err
		}

		yearAllow := allow + carry
		vacLeft := yearAllow - vacUsed
		if vacLeft < 0 {
			vacLeft = 0
		}

		fmt.Printf("Year %d\n", year)
		fmt.Printf("MONTH   WORKED  EXPECT  DELTA   BAL_END  VAC_USED\n")

		var totW, totE, totD int
		var lastBal int
		for m := 1; m <= 12; m++ {
			a := months[m]
			if a == nil {
				continue
			}
			totW += a.worked
			totE += a.expected
			totD += a.delta
			lastBal = a.balEnd
			fmt.Printf("%04d-%02d  %6s  %6s  %6s  %7s  %6s\n",
				year, m,
				calc.FormatMinutes(a.worked),
				calc.FormatMinutes(a.expected),
				calc.FormatMinutesSigned(a.delta),
				calc.FormatMinutesSigned(a.balEnd),
				calc.FormatMinutes(vacByMonth[m]),
			)
		}

		fmt.Printf("\nTotals: worked=%s expected=%s delta=%s\n",
			calc.FormatMinutes(totW), calc.FormatMinutes(totE), calc.FormatMinutesSigned(totD))
		fmt.Printf("Balance end of year: %s (includes initial balance %s)\n",
			calc.FormatMinutesSigned(lastBal), calc.FormatMinutesSigned(initialBal))
		fmt.Printf("Vacation allowance:  %s (allowance %s + carryover %s)\n",
			calc.FormatMinutes(yearAllow), calc.FormatMinutes(allow), calc.FormatMinutes(carry))
		fmt.Printf("Vacation used:       %s\n", calc.FormatMinutes(vacUsed))
		fmt.Printf("Vacation left:       %s\n", calc.FormatMinutes(vacLeft))
		return nil
	},
}

func init() {
	reportCmd.AddCommand(reportDayCmd)
	reportCmd.AddCommand(reportWeekCmd)
	reportCmd.AddCommand(reportMonthCmd)
	reportCmd.AddCommand(reportYearCmd)

	reportYearCmd.Flags().IntVar(&repYear, "year", 0, "Year (e.g. 2026). Default: derived from --date or today")
	reportCmd.PersistentFlags().StringVar(&repDate, "date", "", "Date (YYYY-MM-DD). Use '-' to read from stdin. Default: today")
}
