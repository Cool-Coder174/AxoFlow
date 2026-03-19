package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/runs"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type panel int

const (
	panelWorkspace panel = iota
	panelAdapters
	panelPlan
	panelEvents
	panelCount
)

type view int

const (
	viewHome view = iota
	viewScan
	viewPlan
	viewRun
)

type scanDoneMsg struct{ profile models.RepoProfile }
type planDoneMsg struct{ plan models.Plan }
type runDoneMsg struct {
	run models.Run
	plan models.Plan
}
type tickMsg struct{}

type Model struct {
	app         *app.App
	width       int
	height      int
	focus       panel
	currentView view
	profile     *models.RepoProfile
	plan        *models.Plan
	lastRun     *models.Run
	events      []models.Event
	adapterInfo []adapterStatus
	scanning    bool
	planning    bool
	running     bool
	statusMsg   string
	goalInput   string
	inputMode   bool
	inputBuffer string
	err         error
}

type adapterStatus struct {
	name    string
	display string
	found   bool
	caps    []adapters.Capability
}

func initialModel(a *app.App) Model {
	m := Model{
		app:   a,
		focus: panelWorkspace,
	}
	m.refreshAdapters()
	return m
}

func (m *Model) refreshAdapters() {
	var statuses []adapterStatus
	for _, a := range m.app.Registry.All() {
		statuses = append(statuses, adapterStatus{
			name:    a.Name(),
			display: a.DisplayName(),
			found:   a.Detect(),
			caps:    a.Capabilities(),
		})
	}
	m.adapterInfo = statuses
}

func Run(a *app.App) error {
	p := tea.NewProgram(initialModel(a), tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return doScan(m.app.RepoRoot)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKey(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case scanDoneMsg:
		m.scanning = false
		m.profile = &msg.profile
		m.statusMsg = "Scan complete"
		return m, nil

	case planDoneMsg:
		m.planning = false
		m.plan = &msg.plan
		m.statusMsg = "Plan hatched"
		return m, nil

	case runDoneMsg:
		m.running = false
		m.lastRun = &msg.run
		m.plan = &msg.plan
		m.statusMsg = fmt.Sprintf("Run %s — %s", msg.run.ID[:8], msg.run.Status)
		return m, nil

	case tickMsg:
		return m, nil
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.inputMode {
		return m.handleInputKey(msg)
	}

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab":
		m.focus = (m.focus + 1) % panelCount
		return m, nil

	case "shift+tab":
		m.focus = (m.focus - 1 + panelCount) % panelCount
		return m, nil

	case "s":
		if !m.scanning {
			m.scanning = true
			m.statusMsg = "Scanning workspace…"
			return m, doScan(m.app.RepoRoot)
		}

	case "p":
		m.inputMode = true
		m.inputBuffer = ""
		m.statusMsg = "Enter goal for plan…"
		return m, nil

	case "r":
		if m.plan != nil && !m.running {
			m.running = true
			m.statusMsg = "Executing run…"
			return m, doRun(m.app, *m.plan)
		}
		if m.plan == nil {
			m.statusMsg = "No plan — press 'p' to create one"
		}

	case "a":
		m.refreshAdapters()
		m.focus = panelAdapters
		return m, nil

	case "?":
		m.statusMsg = "q:quit s:scan p:plan r:run a:adapters tab:focus"
		return m, nil
	}

	return m, nil
}

func (m Model) handleInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		goal := m.inputBuffer
		m.inputMode = false
		m.inputBuffer = ""
		if goal != "" {
			m.planning = true
			m.statusMsg = "Hatching plan…"
			return m, doPlan(m.app, goal)
		}
		m.statusMsg = "Plan cancelled"
		return m, nil

	case "esc":
		m.inputMode = false
		m.inputBuffer = ""
		m.statusMsg = ""
		return m, nil

	case "backspace":
		if len(m.inputBuffer) > 0 {
			m.inputBuffer = m.inputBuffer[:len(m.inputBuffer)-1]
		}
		return m, nil

	default:
		if len(msg.String()) == 1 || msg.String() == " " {
			m.inputBuffer += msg.String()
		}
		return m, nil
	}
}

func (m Model) View() string {
	if m.width == 0 {
		return "  Loading AxoFlow…"
	}

	w := m.width
	if w > 120 {
		w = 120
	}

	var sections []string
	sections = append(sections, m.renderHeader(w))
	sections = append(sections, m.renderPanels(w))
	sections = append(sections, m.renderFooter(w))

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Left, lipgloss.Top,
		strings.Join(sections, "\n"),
	)
}

func (m Model) renderHeader(w int) string {
	logo := `
   ┌──────────────────────────────────────┐
   │   ><(((º>    A x o F l o w          │
   │   coding agent orchestration         │
   └──────────────────────────────────────┘`

	return titleStyle.Width(w).Render(logo)
}

func (m Model) renderPanels(w int) string {
	half := (w - 4) / 2
	if half < 30 {
		half = w - 2
	}

	leftPanels := lipgloss.JoinVertical(lipgloss.Left,
		m.renderWorkspacePanel(half),
		m.renderAdaptersPanel(half),
	)

	rightPanels := lipgloss.JoinVertical(lipgloss.Left,
		m.renderPlanPanel(half),
		m.renderEventsPanel(half),
	)

	if half >= w-2 {
		return lipgloss.JoinVertical(lipgloss.Left, leftPanels, rightPanels)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanels, "  ", rightPanels)
}

func (m Model) renderWorkspacePanel(w int) string {
	style := panelStyle.Width(w)
	if m.focus == panelWorkspace {
		style = focusedPanelStyle.Width(w)
	}

	title := labelStyle.Render("⟡ Workspace Current")
	var content strings.Builder
	content.WriteString(title + "\n")

	if m.profile != nil {
		p := m.profile
		content.WriteString(valueStyle.Render(fmt.Sprintf("  %s", p.Name)) + "\n")
		content.WriteString(dimStyle.Render(fmt.Sprintf("  %s", p.Path)) + "\n")
		if p.IsGit {
			content.WriteString(statusOK.Render("  git ✓") + "\n")
		}
		if len(p.Languages) > 0 {
			content.WriteString(dimStyle.Render(fmt.Sprintf("  %s", strings.Join(p.Languages, " · "))) + "\n")
		}
		if len(p.Frameworks) > 0 {
			content.WriteString(dimStyle.Render(fmt.Sprintf("  %s", strings.Join(p.Frameworks, " + "))) + "\n")
		}
		if p.PackageManager != "" {
			content.WriteString(dimStyle.Render(fmt.Sprintf("  pkg: %s", p.PackageManager)) + "\n")
		}
	} else if m.scanning {
		content.WriteString(dimStyle.Render("  scanning…") + "\n")
	} else {
		content.WriteString(dimStyle.Render("  no scan yet — press 's'") + "\n")
	}

	return style.Render(content.String())
}

func (m Model) renderAdaptersPanel(w int) string {
	style := panelStyle.Width(w)
	if m.focus == panelAdapters {
		style = focusedPanelStyle.Width(w)
	}

	title := labelStyle.Render("⟡ Adapter Pond")
	var content strings.Builder
	content.WriteString(title + "\n")

	for _, a := range m.adapterInfo {
		status := statusErr.Render("○")
		if a.found {
			status = statusOK.Render("●")
		}
		content.WriteString(fmt.Sprintf("  %s %s\n", status, valueStyle.Render(a.display)))
	}

	if len(m.adapterInfo) == 0 {
		content.WriteString(dimStyle.Render("  no adapters registered") + "\n")
	}

	return style.Render(content.String())
}

func (m Model) renderPlanPanel(w int) string {
	style := panelStyle.Width(w)
	if m.focus == panelPlan {
		style = focusedPanelStyle.Width(w)
	}

	title := labelStyle.Render("⟡ Plan Hatchery")
	var content strings.Builder
	content.WriteString(title + "\n")

	if m.inputMode {
		inputStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#00D4AA"))
		content.WriteString(valueStyle.Render("  Goal: ") + inputStyle.Render(m.inputBuffer) + inputStyle.Render("█") + "\n")
	} else if m.plan != nil {
		p := m.plan
		content.WriteString(valueStyle.Render(fmt.Sprintf("  %s", p.Goal)) + "\n")
		content.WriteString(dimStyle.Render(fmt.Sprintf("  adapter: %s  status: %s", p.Adapter, p.Status)) + "\n")
		content.WriteString("\n")
		for _, step := range p.Steps {
			marker := dimStyle.Render("○")
			switch step.Status {
			case models.StepStatusDone:
				marker = statusOK.Render("●")
			case models.StepStatusRunning:
				marker = statusWarn.Render("◐")
			case models.StepStatusFailed:
				marker = statusErr.Render("✕")
			}
			content.WriteString(fmt.Sprintf("  %s %s\n", marker, valueStyle.Render(step.Title)))
		}
	} else if m.planning {
		content.WriteString(dimStyle.Render("  hatching plan…") + "\n")
	} else {
		content.WriteString(dimStyle.Render("  no plan yet — press 'p'") + "\n")
	}

	return style.Render(content.String())
}

func (m Model) renderEventsPanel(w int) string {
	style := panelStyle.Width(w)
	if m.focus == panelEvents {
		style = focusedPanelStyle.Width(w)
	}

	title := labelStyle.Render("⟡ Run Stream")
	var content strings.Builder
	content.WriteString(title + "\n")

	if m.lastRun != nil {
		r := m.lastRun
		statusRender := statusOK.Render(string(r.Status))
		if r.Status == models.RunStatusFailed {
			statusRender = statusErr.Render(string(r.Status))
		}
		content.WriteString(fmt.Sprintf("  run %s  %s\n", dimStyle.Render(r.ID[:8]), statusRender))
		if !r.EndedAt.IsZero() {
			content.WriteString(dimStyle.Render(fmt.Sprintf("  duration: %s", r.EndedAt.Sub(r.StartedAt).Round(time.Millisecond))) + "\n")
		}
	} else if m.running {
		content.WriteString(dimStyle.Render("  executing…") + "\n")
	} else {
		content.WriteString(dimStyle.Render("  no runs yet — press 'r' after planning") + "\n")
	}

	return style.Render(content.String())
}

func (m Model) renderFooter(w int) string {
	var keys []string
	if m.inputMode {
		keys = []string{
			keyStyle.Render("enter") + helpStyle.Render(":submit"),
			keyStyle.Render("esc") + helpStyle.Render(":cancel"),
		}
	} else {
		keys = []string{
			keyStyle.Render("q") + helpStyle.Render(":quit"),
			keyStyle.Render("s") + helpStyle.Render(":scan"),
			keyStyle.Render("p") + helpStyle.Render(":plan"),
			keyStyle.Render("r") + helpStyle.Render(":run"),
			keyStyle.Render("a") + helpStyle.Render(":adapters"),
			keyStyle.Render("tab") + helpStyle.Render(":focus"),
			keyStyle.Render("?") + helpStyle.Render(":help"),
		}
	}

	bar := "  " + strings.Join(keys, "  ")

	status := ""
	if m.statusMsg != "" {
		status = dimStyle.Render("  " + m.statusMsg)
	}

	return footerStyle.Width(w).Render(bar + status)
}

// --- commands ---

func doScan(repoRoot string) tea.Cmd {
	return func() tea.Msg {
		profile, err := repo.Scan(repoRoot)
		if err != nil {
			return scanDoneMsg{profile: models.RepoProfile{Name: "scan failed"}}
		}
		return scanDoneMsg{profile: profile}
	}
}

func doPlan(a *app.App, goal string) tea.Cmd {
	return func() tea.Msg {
		profile := models.RepoProfile{Path: a.RepoRoot, Name: "workspace"}
		if p, err := repo.Scan(a.RepoRoot); err == nil {
			profile = p
		}
		pl := planner.New(a.Registry)
		plan := pl.CreatePlan(goal, profile, a.Config.Policy.RequireApproval)
		if a.Store != nil {
			a.Store.SavePlan(plan)
		}
		return planDoneMsg{plan: plan}
	}
}

func doRun(a *app.App, plan models.Plan) tea.Cmd {
	return func() tea.Msg {
		if a.Store == nil {
			a.EnsureStore()
		}
		runner := runs.New(a.Store, a.Registry)
		run, _ := runner.Execute(context.Background(), &plan)
		return runDoneMsg{run: run, plan: plan}
	}
}

