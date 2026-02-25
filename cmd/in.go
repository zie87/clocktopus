package cmd

import (
	"fmt"
	"time"

	"clocktopus/internal/store"
	"github.com/spf13/cobra"
)

var (
	inDate    string
	inAt      string
	inTag     string
	inComment string
)

var inCmd = &cobra.Command{
	Use:   "in",
	Short: "Clock in (start a work block)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ok, open, err := g.store.HasOpenWorkEntry(g.ctx)
		if err != nil {
			return err
		}
		if ok {
			return fmt.Errorf("already clocked in (open entry id=%d date=%s)", open.ID, open.Date)
		}

		date, err := store.ParseDateArg(inDate, g.app.Loc)
		if err != nil {
			return err
		}

		var start time.Time
		if inAt == "" {
			start = time.Now().In(g.app.Loc)
		} else {
			start, err = store.ParseTimeOnDate(date, inAt, g.app.Loc)
			if err != nil {
				return err
			}
		}

		startUTC := start.UTC().Unix()
		id, err := g.store.InsertWorkEntry(g.ctx, date, &startUTC, nil, inTag, inComment)
		if err != nil {
			return err
		}

		fmt.Printf("Clocked in: id=%d %s %s\n", id, date, start.Format("15:04"))
		return nil
	},
}

func init() {
	inCmd.Flags().StringVar(&inDate, "date", "", "Date (YYYY-MM-DD). Use '-' to read from stdin. Default: today")
	inCmd.Flags().StringVar(&inAt, "at", "", "Start time (HH:MM). Default: now")
	inCmd.Flags().StringVar(&inTag, "tag", "", "Optional tag/project")
	inCmd.Flags().StringVar(&inComment, "comment", "", "Optional comment (rare)")
}
