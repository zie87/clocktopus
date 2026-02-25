package cmd

import (
	"fmt"
	"time"

	"clocktopus/internal/calc"
	"github.com/spf13/cobra"
)

var balanceCmd = &cobra.Command{
	Use:   "balance",
	Short: "Show YTD overtime/undertime and remaining vacation",
	RunE: func(cmd *cobra.Command, args []string) error {
		now := time.Now().In(g.app.Loc)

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

		yStart := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, g.app.Loc)
		yEnd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, g.app.Loc)

		allow, err := calc.LoadLeaveAllowance(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		carry, err := calc.LoadLeaveCarryover(g.ctx, g.app.DB)
		if err != nil {
			return err
		}
		yearAllow := allow + carry

		// YTD delta (does not include initial balance)
		ytdSum, err := calc.Summaries(g.ctx, g.app.DB, g.app.Loc, sched, yStart, yEnd, yStart, 0)
		if err != nil {
			return err
		}
		ytdDelta := 0
		if len(ytdSum) > 0 {
			ytdDelta = ytdSum[len(ytdSum)-1].BalanceMin
		}

		// Total balance since tracking start (includes initial balance)
		totalSum, err := calc.Summaries(g.ctx, g.app.DB, g.app.Loc, sched, trStart, yEnd, trStart, initialBal)
		if err != nil {
			return err
		}
		totalBal := 0
		if len(totalSum) > 0 {
			totalBal = totalSum[len(totalSum)-1].BalanceMin
		}

		// Vacation used in current year
		var used int
		if err := g.app.DB.QueryRowContext(g.ctx, `
	SELECT COALESCE(SUM(minutes),0)
	FROM absences
	WHERE kind='vacation' AND date >= ? AND date <= ?`,
			yStart.Format("2006-01-02"), yEnd.Format("2006-01-02"),
		).Scan(&used); err != nil {
			return err
		}

		remain := yearAllow - used
		if remain < 0 {
			remain = 0
		}

		fmt.Printf("Year: %d  Range: %s..%s\n", now.Year(), yStart.Format("2006-01-02"), yEnd.Format("2006-01-02"))
		fmt.Printf("Initial overtime carry: %s\n", calc.FormatMinutesSigned(initialBal))
		fmt.Printf("YTD delta:              %s\n", calc.FormatMinutesSigned(ytdDelta))
		fmt.Printf("Total balance:          %s\n", calc.FormatMinutesSigned(totalBal))
		fmt.Printf("Vacation allowance:     %s (allowance %s + carryover %s)\n",
			calc.FormatMinutes(yearAllow), calc.FormatMinutes(allow), calc.FormatMinutes(carry))
		fmt.Printf("Vacation used:          %s\n", calc.FormatMinutes(used))
		fmt.Printf("Vacation left:          %s\n", calc.FormatMinutes(remain))
		return nil
	},
}
