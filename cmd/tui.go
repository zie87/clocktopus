package cmd

import (
	"fmt"
	"time"

	"clocktopus/internal/calc"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

var tuiCmd = &cobra.Command{
	Use:   "tui",
	Short: "Interactive week overview (Bubble Tea)",
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := newWeekModel(time.Now().In(g.app.Loc))
		if err != nil {
			return err
		}
		_, err = tea.NewProgram(m).Run()
		return err
	},
}

type weekModel struct {
	day   time.Time
	table table.Model
}

func newWeekModel(day time.Time) (weekModel, error) {
	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Date", Width: 10},
			{Title: "Worked", Width: 6},
			{Title: "Expect", Width: 6},
			{Title: "Delta", Width: 7},
			{Title: "Balance", Width: 7},
			{Title: "Notes", Width: 10},
		}),
		table.WithFocused(true),
	)

	m := weekModel{day: day, table: t}
	if err := m.reload(); err != nil {
		return weekModel{}, err
	}
	return m, nil
}

func (m weekModel) reload() error {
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

	ws := calc.WeekStart(m.day)
	we := ws.AddDate(0, 0, 6)

	initialBal, err := calc.LoadInitialBalance(g.ctx, g.app.DB)
	if err != nil {
		return err
	}

	sum, err := calc.Summaries(g.ctx, g.app.DB, g.app.Loc, sched, ws, we, trStart, initialBal)
	if err != nil {
		return err
	}

	var rows []table.Row
	for _, s := range sum {
		notes := ""
		if s.HasOpen {
			notes += "open "
		}
		if s.HasComment {
			notes += "comment "
		}
		rows = append(rows, table.Row{
			s.Date,
			calc.FormatMinutes(s.WorkedMin),
			calc.FormatMinutes(s.ExpectedMin),
			calc.FormatMinutesSigned(s.DeltaMin),
			calc.FormatMinutesSigned(s.BalanceMin),
			notes,
		})
	}
	m.table.SetRows(rows)
	m.table.SetCursor(0)
	return nil
}

func (m weekModel) Init() tea.Cmd { return nil }

func (m weekModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "left", "h":
			m.day = m.day.AddDate(0, 0, -7)
			_ = m.reload()
			return m, nil
		case "right", "l":
			m.day = m.day.AddDate(0, 0, 7)
			_ = m.reload()
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m weekModel) View() string {
	ws := calc.WeekStart(m.day)
	we := ws.AddDate(0, 0, 6)
	return fmt.Sprintf("Clocktopus — Week %s..%s  (←/→ to change week, q to quit)\n\n%s\n",
		ws.Format("2006-01-02"), we.Format("2006-01-02"), m.table.View())
}
