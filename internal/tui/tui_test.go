package tui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/chat"
	"github.com/axoflow/axoflow/internal/config"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/llm"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/state"
	"github.com/axoflow/axoflow/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

// makeApp builds a minimal *app.App wired to an isolated store so TUI
// tests never touch the real user filesystem beyond the temp dir.
func makeApp(t *testing.T) *app.App {
	t.Helper()
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	return &app.App{
		Config:       config.DefaultConfig(),
		Store:        store,
		Registry:     adapters.DefaultRegistry(),
		LLMRegistry:  llm.DefaultRegistry(llm.ProviderConfig{}),
		WorkspaceMgr: workspace.New(dir),
		RepoRoot:     dir,
	}
}

// makeModel returns a Model preconfigured with app, size, and a chat
// engine so key handling can be exercised without kicking off the real
// tea.Program event loop.
func makeModel(t *testing.T) Model {
	a := makeApp(t)
	m := Model{
		app:         a,
		state:       state.New(),
		width:       120,
		height:      40,
		currentView: viewPlans,
		mode:        NavigationMode,
		chatEngine:  chat.New(a.LLMRegistry),
	}
	return m
}

// pressKey dispatches a single keypress through the Update method and
// returns the resulting model. It mirrors what a real Bubble Tea loop
// would do so tests exercise the same code path as production.
func pressKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	km := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	if key == "enter" {
		km = tea.KeyMsg{Type: tea.KeyEnter}
	}
	updated, _ := m.Update(km)
	casted, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update did not return a Model")
	}
	return casted
}

// TestApprovePromotesSelectionToCurrentPlan is the regression for the
// old bug where the highlighted row and the "current plan" were tracked
// separately, letting an operator approve or run a plan they weren't
// looking at. After pressing 'A', current plan must equal the row that
// was highlighted.
func TestApprovePromotesSelectionToCurrentPlan(t *testing.T) {
	m := makeModel(t)
	planA := models.Plan{ID: "aaaa-aaaa", Goal: "A", Status: models.PlanStatusReady, Digest: "da"}
	planB := models.Plan{ID: "bbbb-bbbb", Goal: "B", Status: models.PlanStatusReady, Digest: "db"}
	m.state.Plans = []models.Plan{planA, planB}
	m.state.SelectedPlan = 1 // highlight B

	m = pressKey(t, m, "A")

	if m.state.CurrentPlan == nil {
		t.Fatal("expected CurrentPlan to be set after A")
	}
	if m.state.CurrentPlan.ID != planB.ID {
		t.Errorf("expected current plan %s, got %s", planB.ID, m.state.CurrentPlan.ID)
	}
	if !m.approving {
		t.Error("expected approving flag to be set")
	}
}

// TestApproveDoneUpdatesModel drives the approve message pipeline to
// completion and asserts the model reflects the new plan status and
// clears the pending-approval flag.
func TestApproveDoneUpdatesModel(t *testing.T) {
	m := makeModel(t)
	m.approving = true
	approved := models.Plan{
		ID:             "aaaa-1234",
		Status:         models.PlanStatusApproved,
		Digest:         "d1",
		ApprovedDigest: "d1",
	}
	msg := approveDoneMsg{plan: approved}
	updated, _ := m.Update(msg)
	m = updated.(Model)

	if m.approving {
		t.Error("expected approving flag to clear")
	}
	if m.state.CurrentPlan == nil || m.state.CurrentPlan.ID != approved.ID {
		t.Errorf("expected current plan %s, got %+v", approved.ID, m.state.CurrentPlan)
	}
}

// TestApproveDoneWithErrorSurfacesFailure ensures errors from the
// workflow service are surfaced through the status line rather than
// silently swallowed, and that CurrentPlan is not touched.
func TestApproveDoneWithErrorSurfacesFailure(t *testing.T) {
	m := makeModel(t)
	m.approving = true
	msg := approveDoneMsg{err: errStr("digest mismatch")}
	updated, _ := m.Update(msg)
	m = updated.(Model)

	if m.approving {
		t.Error("expected approving flag to clear on error")
	}
	if m.lastError == "" {
		t.Error("expected lastError to be populated")
	}
	if m.state.CurrentPlan != nil {
		t.Errorf("CurrentPlan should not be set on failed approval, got %+v", m.state.CurrentPlan)
	}
}

// TestRunDoneRecordsChangesMayExist proves the TUI surfaces the
// changes_may_exist warning after a cancelled or aborted run so the
// operator knows to inspect the working tree.
func TestRunDoneRecordsChangesMayExist(t *testing.T) {
	m := makeModel(t)
	m.running = true
	run := models.Run{
		ID:              "run-1234",
		Status:          models.RunStatusCancelled,
		Reason:          models.RunReasonCancelled,
		ChangesMayExist: true,
		StartedAt:       time.Now(),
		EndedAt:         time.Now(),
	}
	plan := models.Plan{ID: "plan-1"}
	updated, _ := m.Update(runDoneMsg{run: run, plan: plan})
	m = updated.(Model)

	if m.running {
		t.Error("expected running to clear")
	}
	if m.statusMsg == "" {
		t.Fatal("expected statusMsg to be populated")
	}
	if !containsSubstr(m.statusMsg, "changes_may_exist") {
		t.Errorf("expected status to mention changes_may_exist, got %q", m.statusMsg)
	}
}

// TestExecuteKeyRequiresSelection verifies that x/X/A/R without a
// selected plan display a helpful status rather than crashing or
// dispatching an execute command with a nil plan.
func TestExecuteKeyRequiresSelection(t *testing.T) {
	for _, key := range []string{"A", "R", "x", "X"} {
		m := makeModel(t)
		// No plans loaded; pressing the key should produce a status
		// message and not touch the running/approving flags.
		out := pressKey(t, m, key)
		if out.running || out.approving {
			t.Errorf("%s should not start work without a selection", key)
		}
		if out.statusMsg == "" {
			t.Errorf("%s should surface a status hint", key)
		}
	}
}

// TestQuitKeyExits sanity-checks the quit path: pressing 'q' returns a
// tea.Cmd that resolves to tea.QuitMsg{}. This guards against a
// refactor accidentally dropping the quit binding.
func TestQuitKeyExits(t *testing.T) {
	m := makeModel(t)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	got := cmd()
	if _, ok := got.(tea.QuitMsg); !ok {
		t.Errorf("expected tea.QuitMsg, got %T", got)
	}
}

// containsSubstr is inlined so the file doesn't take a dependency on
// strings just for a substring test in one place.
func containsSubstr(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

type errStr string

func (e errStr) Error() string { return string(e) }
