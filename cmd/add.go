package cmd

import (
	"fmt"

	"clocktopus/internal/store"
	"github.com/spf13/cobra"
)

var (
	addDate    string
	addStart   string
	addEnd     string
	addTag     string
	addComment string
)

var addCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a manual work block",
	RunE: func(cmd *cobra.Command, args []string) error {
		date, err := store.ParseDateArg(addDate, g.app.Loc)
		if err != nil {
			return err
		}
		if addStart == "" || addEnd == "" {
			return fmt.Errorf("--start and --end are required")
		}

		st, err := store.ParseTimeOnDate(date, addStart, g.app.Loc)
		if err != nil {
			return err
		}
		en, err := store.ParseTimeOnDate(date, addEnd, g.app.Loc)
		if err != nil {
			return err
		}
		if !en.After(st) {
			return fmt.Errorf("end must be after start")
		}

		stu := st.UTC().Unix()
		enu := en.UTC().Unix()
		id, err := g.store.InsertWorkEntry(g.ctx, date, &stu, &enu, addTag, addComment)
		if err != nil {
			return err
		}

		fmt.Printf("Added: id=%d %s %s-%s\n", id, date, st.Format("15:04"), en.Format("15:04"))
		return nil
	},
}

func init() {
	addCmd.Flags().StringVar(&addDate, "date", "", "Date (YYYY-MM-DD). Use '-' to read from stdin. Default: today")
	addCmd.Flags().StringVar(&addStart, "start", "", "Start time (HH:MM) (required)")
	addCmd.Flags().StringVar(&addEnd, "end", "", "End time (HH:MM) (required)")
	addCmd.Flags().StringVar(&addTag, "tag", "", "Optional tag/project")
	addCmd.Flags().StringVar(&addComment, "comment", "", "Optional comment (rare)")
}
