package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"clocktopus/internal/app"
	"clocktopus/internal/store"
	"github.com/spf13/cobra"
)

var (
	rootCmd = &cobra.Command{
		Use:   "clocktopus",
		Short: "Clocktopus — a local-first CLI/TUI time tracker",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return initApp()
		},
		PersistentPostRunE: func(cmd *cobra.Command, args []string) error {
			if g.app != nil {
				return g.app.Close()
			}
			return nil
		},
	}

	g struct {
		app   *app.App
		store *store.Store
		ctx   context.Context

		dbPath   string
		timezone string
	}
)

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&g.dbPath, "db", "", "Path to SQLite DB (or set CLOCKTOPUS_DB)")
	rootCmd.PersistentFlags().StringVar(&g.timezone, "tz", "", "Timezone (IANA, e.g. Europe/Zurich). Default: system timezone")

	rootCmd.AddCommand(inCmd)
	rootCmd.AddCommand(outCmd)
	rootCmd.AddCommand(addCmd)
	rootCmd.AddCommand(absenceCmd)
	rootCmd.AddCommand(reportCmd)
	rootCmd.AddCommand(balanceCmd)
	rootCmd.AddCommand(tuiCmd)
	rootCmd.AddCommand(configCmd)
}

func initApp() error {
	g.ctx = context.Background()

	a, err := app.Open(app.Options{DBPath: g.dbPath, Timezone: g.timezone})
	if err != nil {
		return err
	}
	g.app = a
	g.store = store.New(a.DB, a.Loc)

	if err := g.store.Migrate(g.ctx); err != nil {
		_ = a.Close()
		return err
	}

	// If timezone flag not provided, keep stored timezone in settings (best-effort)
	if g.timezone == "" {
		if tz, err := g.store.GetSetting(g.ctx, "timezone"); err == nil && tz != "" {
			if loc, err := time.LoadLocation(tz); err == nil {
				g.app.Loc = loc
				g.store.Loc = loc
			}
		}
	}

	return nil
}
