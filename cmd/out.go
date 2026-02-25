package cmd

import (
	"fmt"
	"time"

	"clocktopus/internal/store"
	"github.com/spf13/cobra"
)

var outAt string

var outCmd = &cobra.Command{
	Use:   "out",
	Short: "Clock out (end the currently open work block)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ok, open, err := g.store.HasOpenWorkEntry(g.ctx)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("not clocked in (no open work entry)")
		}

		var end time.Time
		if outAt == "" {
			end = time.Now().In(g.app.Loc)
		} else {
			end, err = store.ParseTimeOnDate(open.Date, outAt, g.app.Loc)
			if err != nil {
				return err
			}
		}

		endUTC := end.UTC().Unix()
		id, err := g.store.CloseOpenEntry(g.ctx, endUTC)
		if err != nil {
			return err
		}

		fmt.Printf("Clocked out: id=%d %s %s\n", id, open.Date, end.Format("15:04"))
		return nil
	},
}

func init() {
	outCmd.Flags().StringVar(&outAt, "at", "", "End time (HH:MM). Default: now")
}
