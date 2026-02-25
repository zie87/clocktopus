package cmd

import (
	"fmt"

	"clocktopus/internal/store"
	"github.com/spf13/cobra"
)

var absenceCmd = &cobra.Command{
	Use:   "absence",
	Short: "Record absences (vacation/sick/public-holiday/other)",
}

var (
	absDate string
	absMin  int
	absHrs  float64
	absNote string
)

func addAbsenceSub(kind string) *cobra.Command {
	c := &cobra.Command{
		Use:   kind,
		Short: "Record " + kind,
		RunE: func(cmd *cobra.Command, args []string) error {
			date, err := store.ParseDateArg(absDate, g.app.Loc)
			if err != nil {
				return err
			}
			minutes := absMin
			if minutes == 0 && absHrs > 0 {
				minutes = int(absHrs * 60.0)
			}
			if minutes <= 0 {
				return fmt.Errorf("provide --minutes or --hours > 0")
			}
			id, err := g.store.InsertAbsence(g.ctx, date, kind, minutes, absNote)
			if err != nil {
				return err
			}
			fmt.Printf("Absence added: id=%d %s %s %dmin\n", id, date, kind, minutes)
			return nil
		},
	}
	c.Flags().StringVar(&absDate, "date", "", "Date (YYYY-MM-DD). Use '-' to read from stdin. Default: today")
	c.Flags().IntVar(&absMin, "minutes", 0, "Minutes absent")
	c.Flags().Float64Var(&absHrs, "hours", 0, "Hours absent (fractional allowed)")
	c.Flags().StringVar(&absNote, "note", "", "Optional note")
	return c
}

func init() {
	absenceCmd.AddCommand(addAbsenceSub("vacation"))
	absenceCmd.AddCommand(addAbsenceSub("sick"))
	absenceCmd.AddCommand(addAbsenceSub("public_holiday"))
	absenceCmd.AddCommand(addAbsenceSub("other"))
}
