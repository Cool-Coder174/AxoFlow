package logs

import (
	"fmt"
	"strings"

	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
)

type Logger struct {
	Store *db.Store
}

func New(store *db.Store) *Logger {
	return &Logger{Store: store}
}

func (l *Logger) ReplayRun(runID string) (string, error) {
	run, err := l.Store.GetRun(runID)
	if err != nil {
		return "", fmt.Errorf("run not found: %w", err)
	}

	events, err := l.Store.EventsForRun(runID)
	if err != nil {
		return "", fmt.Errorf("events: %w", err)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("  Run: %s\n", run.ID[:8]))
	b.WriteString(fmt.Sprintf("  Plan: %s\n", run.PlanID[:8]))
	b.WriteString(fmt.Sprintf("  Adapter: %s\n", run.Adapter))
	b.WriteString(fmt.Sprintf("  Status: %s\n", run.Status))
	b.WriteString(fmt.Sprintf("  Started: %s\n", run.StartedAt.Format("2006-01-02 15:04:05")))
	if !run.EndedAt.IsZero() {
		b.WriteString(fmt.Sprintf("  Ended: %s\n", run.EndedAt.Format("2006-01-02 15:04:05")))
		b.WriteString(fmt.Sprintf("  Duration: %s\n", run.EndedAt.Sub(run.StartedAt).Round(1e6)))
	}

	if len(events) > 0 {
		b.WriteString(fmt.Sprintf("\n  Event stream (%d events):\n", len(events)))
		for _, e := range events {
			icon := eventIcon(e.Kind)
			b.WriteString(fmt.Sprintf("    %s [%s] %s — %s\n",
				e.CreatedAt.Format("15:04:05"),
				icon,
				e.Kind,
				e.Message,
			))
		}
	}

	return b.String(), nil
}

func FormatEvents(events []models.Event) string {
	if len(events) == 0 {
		return "  No events recorded yet.\n"
	}
	var b strings.Builder
	for _, e := range events {
		icon := eventIcon(e.Kind)
		b.WriteString(fmt.Sprintf("  %s %s %s — %s\n",
			e.CreatedAt.Format("15:04:05"),
			icon,
			e.Kind,
			e.Message,
		))
	}
	return b.String()
}

func eventIcon(kind models.EventKind) string {
	switch kind {
	case models.EventPlanCreated:
		return "📋"
	case models.EventRunStarted:
		return "▶"
	case models.EventStepStarted:
		return "→"
	case models.EventStepDone:
		return "✓"
	case models.EventStepFailed:
		return "✕"
	case models.EventRunDone:
		return "●"
	case models.EventRunFailed:
		return "✕"
	case models.EventScanDone:
		return "◎"
	case models.EventAdapterCall:
		return "⇄"
	case models.EventPolicyBlock:
		return "⊘"
	default:
		return "·"
	}
}
