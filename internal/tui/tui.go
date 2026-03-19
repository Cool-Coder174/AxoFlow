package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/axoflow/axoflow/internal/repo/domains"
	"github.com/axoflow/axoflow/internal/repo/introspect"
	"github.com/axoflow/axoflow/internal/repo/synthesis"
	"github.com/axoflow/axoflow/internal/runs"
	"github.com/axoflow/axoflow/internal/state"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type viewID int

const (
	viewHome viewID = iota
	viewOverview
	viewModules
	viewMemory
	viewPlans
	viewRuns
	viewAdapters
	viewHelp
	viewCount
)

var viewNames = map[viewID]string{
	viewHome:     "Home",
	viewOverview: "Overview",
	viewModules:  "Modules",
	viewMemory:   "Memory",
	viewPlans:    "Plans",
	viewRuns:     "Runs",
	viewAdapters: "Adapters",
	viewHelp:     "Help",
}

var viewKeys = map[viewID]string{
	viewHome:     "h",
	viewOverview: "o",
	viewModules:  "m",
	viewMemory:   "y",
	viewPlans:    "p",
	viewRuns:     "r",
	viewAdapters: "a",
	viewHelp:     "?",
}

type scanDoneMsg struct {
	profile models.RepoProfile
	graph   models.ModuleGraph
	memory  models.RepoMemory
}
type planDoneMsg struct{ plan models.Plan }
type runDoneMsg struct {
	run  models.Run
	plan models.Plan
}
type loadDataMsg struct {
	plans []models.Plan
	runs  []models.Run
}
type tickMsg struct{}

type Model struct {
	app         *app.App
	state       *state.AppState
	width       int
	height      int
	currentView viewID
	adapterInfo []adapterStatus
	scanning    bool
	planning    bool
	running     bool
	statusMsg   string
	inputMode   bool
	inputBuffer string
	scrollY     int
}

type adapterStatus struct {
	name    string
	display string
	found   bool
	caps    []adapters.Capability
	health  adapters.Health
}

func initialModel(a *app.App) Model {
	m := Model{
		app:         a,
		state:       state.New(),
		currentView: viewHome,
	}
	m.refreshAdapters()
	return m
}

func (m *Model) refreshAdapters() {
	ctx := context.Background()
	var statuses []adapterStatus
	for _, a := range m.app.Registry.All() {
		statuses = append(statuses, adapterStatus{
			name:    a.Name(),
			display: a.DisplayName(),
			found:   a.Detect(),
			caps:    a.Capabilities(),
			health:  a.Healthcheck(ctx),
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
	return tea.Batch(
		doScan(m.app),
		doLoadData(m.app),
	)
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
		m.state.SetProfile(msg.profile)
		m.state.SetGraph(msg.graph)
		m.state.SetMemory(msg.memory)
		m.statusMsg = fmt.Sprintf("Scan complete — %d modules, %d notes", len(msg.graph.Modules), len(msg.memory.Notes))
		return m, nil

	case planDoneMsg:
		m.planning = false
		m.state.SetCurrentPlan(msg.plan)
		m.state.Plans = append([]models.Plan{msg.plan}, m.state.Plans...)
		m.statusMsg = "Plan hatched"
		return m, nil

	case runDoneMsg:
		m.running = false
		m.state.SetCurrentRun(msg.run)
		m.state.CurrentPlan = &msg.plan
		m.state.Runs = append([]models.Run{msg.run}, m.state.Runs...)
		m.statusMsg = fmt.Sprintf("Run %s — %s", msg.run.ID[:8], msg.run.Status)
		return m, nil

	case loadDataMsg:
		m.state.Plans = msg.plans
		m.state.Runs = msg.runs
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
		m.currentView = (m.currentView + 1) % viewCount
		m.scrollY = 0
		return m, nil

	case "shift+tab":
		m.currentView = (m.currentView - 1 + viewCount) % viewCount
		m.scrollY = 0
		return m, nil

	case "h":
		m.currentView = viewHome
		m.scrollY = 0
		return m, nil

	case "o":
		m.currentView = viewOverview
		m.scrollY = 0
		return m, nil

	case "m":
		m.currentView = viewModules
		m.scrollY = 0
		return m, nil

	case "y":
		m.currentView = viewMemory
		m.scrollY = 0
		return m, nil

	case "p":
		m.currentView = viewPlans
		m.scrollY = 0
		return m, nil

	case "r":
		m.currentView = viewRuns
		m.scrollY = 0
		return m, nil

	case "a":
		m.currentView = viewAdapters
		m.refreshAdapters()
		m.scrollY = 0
		return m, nil

	case "?":
		m.currentView = viewHelp
		m.scrollY = 0
		return m, nil

	case "s":
		if !m.scanning {
			m.scanning = true
			m.statusMsg = "Scanning workspace…"
			return m, doScan(m.app)
		}

	case "n":
		m.inputMode = true
		m.inputBuffer = ""
		m.statusMsg = "Enter goal for new plan…"
		return m, nil

	case "x":
		if m.state.CurrentPlan != nil && !m.running {
			m.running = true
			m.statusMsg = "Executing run…"
			return m, doRun(m.app, *m.state.CurrentPlan)
		}
		if m.state.CurrentPlan == nil {
			m.statusMsg = "No plan — press 'n' to create one"
		}

	case "g":
		if !m.scanning {
			m.scanning = true
			m.statusMsg = "Refreshing graph…"
			return m, doScan(m.app)
		}

	case "up", "k":
		switch m.currentView {
		case viewModules:
			if m.state.SelectedModule > 0 {
				m.state.SelectedModule--
			}
		case viewPlans:
			if m.state.SelectedPlan > 0 {
				m.state.SelectedPlan--
			}
		case viewRuns:
			if m.state.SelectedRun > 0 {
				m.state.SelectedRun--
			}
		default:
			if m.scrollY > 0 {
				m.scrollY--
			}
		}
		return m, nil

	case "down", "j":
		switch m.currentView {
		case viewModules:
			if m.state.Graph != nil && m.state.SelectedModule < len(m.state.Graph.Modules)-1 {
				m.state.SelectedModule++
			}
		case viewPlans:
			if m.state.SelectedPlan < len(m.state.Plans)-1 {
				m.state.SelectedPlan++
			}
		case viewRuns:
			if m.state.SelectedRun < len(m.state.Runs)-1 {
				m.state.SelectedRun++
			}
		default:
			m.scrollY++
		}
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
			return m, doPlan(m.app, goal, m.state)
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
	if w > 140 {
		w = 140
	}

	var sections []string
	sections = append(sections, m.renderHeader(w))
	sections = append(sections, m.renderTabs(w))
	sections = append(sections, m.renderCurrentView(w))
	sections = append(sections, m.renderFooter(w))

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Left, lipgloss.Top,
		strings.Join(sections, "\n"),
	)
}

func (m Model) renderHeader(w int) string {
	logo := `   ><(((º>  A x o F l o w  ─  coding agent orchestration`
	return titleStyle.Width(w).Render(logo)
}

func (m Model) renderTabs(w int) string {
	var tabs []string
	for v := viewID(0); v < viewCount; v++ {
		name := viewNames[v]
		key := viewKeys[v]
		if v == m.currentView {
			tabs = append(tabs, tabActiveStyle.Render(fmt.Sprintf(" %s(%s) ", name, key)))
		} else {
			tabs = append(tabs, tabInactiveStyle.Render(fmt.Sprintf(" %s(%s) ", name, key)))
		}
	}
	return "  " + strings.Join(tabs, dimStyle.Render("│"))
}

func (m Model) renderCurrentView(w int) string {
	contentHeight := m.height - 8
	if contentHeight < 10 {
		contentHeight = 10
	}

	var content string
	switch m.currentView {
	case viewHome:
		content = m.renderHomeView(w)
	case viewOverview:
		content = m.renderOverviewView(w)
	case viewModules:
		content = m.renderModulesView(w)
	case viewMemory:
		content = m.renderMemoryView(w)
	case viewPlans:
		content = m.renderPlansView(w)
	case viewRuns:
		content = m.renderRunsView(w)
	case viewAdapters:
		content = m.renderAdaptersView(w)
	case viewHelp:
		content = m.renderHelpView(w)
	}

	return lipgloss.NewStyle().
		MaxHeight(contentHeight).
		Width(w).
		Render(content)
}

// --- Home View ---

func (m Model) renderHomeView(w int) string {
	half := (w - 4) / 2
	if half < 30 {
		half = w - 2
	}

	left := m.renderWorkspaceCard(half)
	right := m.renderStatusCard(half)

	if half >= w-2 {
		return lipgloss.JoinVertical(lipgloss.Left, left, right)
	}
	top := lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)

	bottom := ""
	if m.inputMode {
		inputLine := lipgloss.NewStyle().Foreground(cyan).Render(m.inputBuffer + "█")
		bottom = panelStyle.Width(w-2).Render(
			labelStyle.Render("⟡ New Plan Goal") + "\n  " + inputLine,
		)
	} else if m.state.CurrentPlan != nil {
		p := m.state.CurrentPlan
		planCard := labelStyle.Render("⟡ Latest Plan") + "\n"
		planCard += valueStyle.Render(fmt.Sprintf("  %s", p.Goal)) + "\n"
		planCard += dimStyle.Render(fmt.Sprintf("  %s · %d steps · %s", p.ID[:8], len(p.Steps), p.Status))
		bottom = panelStyle.Width(w-2).Render(planCard)
	}

	if bottom != "" {
		return lipgloss.JoinVertical(lipgloss.Left, top, bottom)
	}
	return top
}

func (m Model) renderWorkspaceCard(w int) string {
	title := labelStyle.Render("⟡ Workspace Current")
	var content strings.Builder
	content.WriteString(title + "\n")

	if m.state.Profile != nil {
		p := m.state.Profile
		content.WriteString(valueStyle.Render(fmt.Sprintf("  %s", p.Name)) + "\n")
		content.WriteString(dimStyle.Render(fmt.Sprintf("  %s", p.Path)) + "\n")
		if p.IsGit {
			content.WriteString(statusOK.Render("  git ✓") + "\n")
		}
		if len(p.Languages) > 0 {
			content.WriteString(dimStyle.Render(fmt.Sprintf("  %s", strings.Join(p.Languages, " · "))) + "\n")
		}
		content.WriteString(dimStyle.Render(fmt.Sprintf("  %d modules · %d notes · %d plans · %d runs",
			m.state.ModuleCount(), m.state.NoteCount(), m.state.PlanCount(), m.state.RunCount())) + "\n")
	} else if m.scanning {
		content.WriteString(dimStyle.Render("  scanning…") + "\n")
	} else {
		content.WriteString(dimStyle.Render("  no scan yet — press 's'") + "\n")
	}

	return panelStyle.Width(w).Render(content.String())
}

func (m Model) renderStatusCard(w int) string {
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
		content.WriteString(dimStyle.Render("  no adapters") + "\n")
	}

	return panelStyle.Width(w).Render(content.String())
}

// --- Overview View ---

func (m Model) renderOverviewView(w int) string {
	style := panelStyle.Width(w - 2)
	title := labelStyle.Render("⟡ Repo Overview")
	var c strings.Builder
	c.WriteString(title + "\n\n")

	if m.state.Profile == nil {
		c.WriteString(dimStyle.Render("  No scan data — press 's' to scan") + "\n")
		return style.Render(c.String())
	}

	p := m.state.Profile
	c.WriteString(sectionTitle.Render("  Languages & Frameworks") + "\n")
	if len(p.Languages) > 0 {
		c.WriteString(valueStyle.Render("  "+strings.Join(p.Languages, " · ")) + "\n")
	}
	if len(p.Frameworks) > 0 {
		c.WriteString(valueStyle.Render("  "+strings.Join(p.Frameworks, " + ")) + "\n")
	}
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Commands") + "\n")
	if p.BuildCmd != "" {
		c.WriteString(fmt.Sprintf("  build: %s\n", dimStyle.Render(p.BuildCmd)))
	}
	if p.TestCmd != "" {
		c.WriteString(fmt.Sprintf("  test:  %s\n", dimStyle.Render(p.TestCmd)))
	}
	if p.LintCmd != "" {
		c.WriteString(fmt.Sprintf("  lint:  %s\n", dimStyle.Render(p.LintCmd)))
	}
	if p.DevCmd != "" {
		c.WriteString(fmt.Sprintf("  dev:   %s\n", dimStyle.Render(p.DevCmd)))
	}
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Workspace") + "\n")
	if p.IsMonorepo {
		c.WriteString(statusWarn.Render("  Monorepo detected") + "\n")
	}
	if p.PackageManager != "" {
		c.WriteString(dimStyle.Render(fmt.Sprintf("  Package manager: %s", p.PackageManager)) + "\n")
	}
	c.WriteString(dimStyle.Render(fmt.Sprintf("  Fingerprint: %s", p.Fingerprint)) + "\n")

	if len(p.TopFiles) > 0 {
		c.WriteString("\n")
		c.WriteString(sectionTitle.Render("  Key Files") + "\n")
		c.WriteString(dimStyle.Render("  "+strings.Join(p.TopFiles, ", ")) + "\n")
	}

	return style.Render(c.String())
}

// --- Modules View ---

func (m Model) renderModulesView(w int) string {
	style := panelStyle.Width(w - 2)
	title := labelStyle.Render("⟡ Module Reef")
	var c strings.Builder
	c.WriteString(title + "\n\n")

	if m.state.Graph == nil || len(m.state.Graph.Modules) == 0 {
		c.WriteString(dimStyle.Render("  No modules detected — press 's' to scan") + "\n")
		return style.Render(c.String())
	}

	for i, mod := range m.state.Graph.Modules {
		prefix := "  "
		if i == m.state.SelectedModule {
			prefix = selectedStyle.Render("▸ ")
		}

		icon := "◆"
		if mod.IsWorkspace {
			icon = "◈"
		}
		ecoTag := tagStyle.Render(string(mod.Ecosystem))
		c.WriteString(fmt.Sprintf("%s%s %s  %s\n", prefix, icon, valueStyle.Render(mod.Name), ecoTag))

		if i == m.state.SelectedModule {
			c.WriteString(dimStyle.Render(fmt.Sprintf("    path: %s", mod.Path)) + "\n")
			if mod.Role != "" {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    role: %s", mod.Role)) + "\n")
			}
			if mod.Version != "" {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    version: %s", mod.Version)) + "\n")
			}
			if mod.BuildCmd != "" {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    build: %s", mod.BuildCmd)) + "\n")
			}
			if mod.TestCmd != "" {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    test: %s", mod.TestCmd)) + "\n")
			}
			if len(mod.Tags) > 0 {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    tags: %s", strings.Join(mod.Tags, ", "))) + "\n")
			}
			if len(mod.Dependents) > 0 {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    dependents: %s", strings.Join(mod.Dependents, ", "))) + "\n")
			}
			c.WriteString("\n")
		}
	}

	if len(m.state.Graph.Edges) > 0 {
		c.WriteString("\n" + sectionTitle.Render("  Dependency Edges") + "\n")
		for _, e := range m.state.Graph.Edges {
			local := ""
			if e.IsLocal {
				local = dimStyle.Render(" (local)")
			}
			c.WriteString(dimStyle.Render(fmt.Sprintf("    %s → %s", e.From, e.To)) + local + "\n")
		}
	}

	return style.Render(c.String())
}

// --- Memory View ---

func (m Model) renderMemoryView(w int) string {
	style := panelStyle.Width(w - 2)
	title := labelStyle.Render("⟡ Memory Pool")
	var c strings.Builder
	c.WriteString(title + "\n\n")

	if m.state.Memory == nil || len(m.state.Memory.Notes) == 0 {
		c.WriteString(dimStyle.Render("  No memory recorded yet — scan first with 's'") + "\n")
		return style.Render(c.String())
	}

	mem := m.state.Memory
	if mem.Fingerprint != "" {
		c.WriteString(dimStyle.Render(fmt.Sprintf("  Fingerprint: %s", mem.Fingerprint)) + "\n")
	}
	if !mem.LastScannedAt.IsZero() {
		c.WriteString(dimStyle.Render(fmt.Sprintf("  Last scan: %s", mem.LastScannedAt.Format("2006-01-02 15:04"))) + "\n")
	}
	c.WriteString("\n")

	if mem.ArchitectureSummary != "" {
		c.WriteString(sectionTitle.Render("  Architecture") + "\n")
		c.WriteString(dimStyle.Render("    "+strings.ReplaceAll(mem.ArchitectureSummary, "\n", "\n    ")) + "\n\n")
	}

	counts := make(map[models.NoteKind]int)
	for _, n := range mem.Notes {
		counts[n.Kind]++
	}
	c.WriteString(sectionTitle.Render("  Notes by Kind") + "\n")
	for kind, count := range counts {
		c.WriteString(fmt.Sprintf("    %s: %d\n", tagStyle.Render(string(kind)), count))
	}

	if len(mem.KnownCommands) > 0 {
		c.WriteString("\n" + sectionTitle.Render("  Known Commands") + "\n")
		for _, cmd := range mem.KnownCommands {
			c.WriteString(dimStyle.Render("    • "+cmd) + "\n")
		}
	}

	shown := 0
	maxShow := 15
	c.WriteString("\n" + sectionTitle.Render("  Recent Notes") + "\n")
	for _, n := range mem.Notes {
		if shown >= maxShow {
			c.WriteString(dimStyle.Render(fmt.Sprintf("    … and %d more", len(mem.Notes)-shown)) + "\n")
			break
		}
		c.WriteString(fmt.Sprintf("    %s %s\n", tagStyle.Render(string(n.Kind)), valueStyle.Render(n.Subject)))
		shown++
	}

	return style.Render(c.String())
}

// --- Plans View ---

func (m Model) renderPlansView(w int) string {
	style := panelStyle.Width(w - 2)
	title := labelStyle.Render("⟡ Plan Hatchery")
	var c strings.Builder
	c.WriteString(title + "\n\n")

	if m.inputMode {
		inputLine := lipgloss.NewStyle().Foreground(cyan).Render(m.inputBuffer + "█")
		c.WriteString(sectionTitle.Render("  New Plan Goal") + "\n")
		c.WriteString("  " + inputLine + "\n\n")
	}

	if len(m.state.Plans) == 0 {
		c.WriteString(dimStyle.Render("  No plans yet — press 'n' to create one") + "\n")
		return style.Render(c.String())
	}

	for i, p := range m.state.Plans {
		prefix := "  "
		if i == m.state.SelectedPlan {
			prefix = selectedStyle.Render("▸ ")
		}

		statusColor := dimStyle
		switch p.Status {
		case models.PlanStatusDone:
			statusColor = statusOK
		case models.PlanStatusFailed:
			statusColor = statusErr
		case models.PlanStatusRunning:
			statusColor = statusWarn
		}

		c.WriteString(fmt.Sprintf("%s%s  %s  %s\n",
			prefix,
			valueStyle.Render(truncate(p.Goal, 50)),
			statusColor.Render(string(p.Status)),
			dimStyle.Render(p.ID[:8]),
		))

		if i == m.state.SelectedPlan {
			c.WriteString(dimStyle.Render(fmt.Sprintf("    adapter: %s  steps: %d", p.Adapter, len(p.Steps))) + "\n")
			if len(p.TargetModules) > 0 {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    targets: %s", strings.Join(p.TargetModules, ", "))) + "\n")
			}
			c.WriteString(dimStyle.Render(fmt.Sprintf("    created: %s", p.CreatedAt.Format("2006-01-02 15:04"))) + "\n")
			c.WriteString("\n")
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
				c.WriteString(fmt.Sprintf("    %s %s\n", marker, valueStyle.Render(step.Title)))
			}
			if len(p.RiskNotes) > 0 {
				c.WriteString("\n")
				for _, r := range p.RiskNotes {
					c.WriteString(statusWarn.Render("    ⚠ ") + dimStyle.Render(r) + "\n")
				}
			}
			c.WriteString("\n")
		}
	}

	return style.Render(c.String())
}

// --- Runs View ---

func (m Model) renderRunsView(w int) string {
	style := panelStyle.Width(w - 2)
	title := labelStyle.Render("⟡ Run Stream")
	var c strings.Builder
	c.WriteString(title + "\n\n")

	if len(m.state.Runs) == 0 {
		c.WriteString(dimStyle.Render("  No runs yet — create a plan with 'n', then execute with 'x'") + "\n")
		return style.Render(c.String())
	}

	for i, r := range m.state.Runs {
		prefix := "  "
		if i == m.state.SelectedRun {
			prefix = selectedStyle.Render("▸ ")
		}

		statusColor := dimStyle
		switch r.Status {
		case models.RunStatusDone:
			statusColor = statusOK
		case models.RunStatusFailed:
			statusColor = statusErr
		case models.RunStatusRunning:
			statusColor = statusWarn
		}

		duration := ""
		if !r.EndedAt.IsZero() {
			duration = r.EndedAt.Sub(r.StartedAt).Round(time.Millisecond).String()
		}

		dryTag := ""
		if r.DryRun {
			dryTag = tagStyle.Render(" [dry]")
		}

		c.WriteString(fmt.Sprintf("%s%s  %s  %s  %s%s\n",
			prefix,
			dimStyle.Render(r.ID[:8]),
			statusColor.Render(string(r.Status)),
			dimStyle.Render(r.Adapter),
			dimStyle.Render(duration),
			dryTag,
		))

		if i == m.state.SelectedRun {
			c.WriteString(dimStyle.Render(fmt.Sprintf("    plan: %s", r.PlanID[:8])) + "\n")
			c.WriteString(dimStyle.Render(fmt.Sprintf("    started: %s", r.StartedAt.Format("2006-01-02 15:04:05"))) + "\n")
			if r.Error != "" {
				c.WriteString(statusErr.Render(fmt.Sprintf("    error: %s", r.Error)) + "\n")
			}
			c.WriteString("\n")
		}
	}

	return style.Render(c.String())
}

// --- Adapters View ---

func (m Model) renderAdaptersView(w int) string {
	style := panelStyle.Width(w - 2)
	title := labelStyle.Render("⟡ Adapter Pond")
	var c strings.Builder
	c.WriteString(title + "\n\n")

	for _, a := range m.adapterInfo {
		icon := statusErr.Render("○")
		statusText := statusErr.Render("not found")
		if a.found {
			icon = statusOK.Render("●")
			statusText = statusOK.Render("available")
		}

		c.WriteString(fmt.Sprintf("  %s %s  %s\n", icon, valueStyle.Render(a.display), statusText))

		caps := make([]string, len(a.caps))
		for i, cap := range a.caps {
			caps[i] = string(cap)
		}
		c.WriteString(dimStyle.Render(fmt.Sprintf("    capabilities: %s", strings.Join(caps, ", "))) + "\n")

		if a.health.Detail != "" {
			c.WriteString(dimStyle.Render(fmt.Sprintf("    detail: %s", a.health.Detail)) + "\n")
		}
		if a.health.Version != "" {
			c.WriteString(dimStyle.Render(fmt.Sprintf("    version: %s", a.health.Version)) + "\n")
		}
		c.WriteString("\n")
	}

	return style.Render(c.String())
}

// --- Help View ---

func (m Model) renderHelpView(w int) string {
	style := panelStyle.Width(w - 2)
	var c strings.Builder
	c.WriteString(labelStyle.Render("⟡ AxoFlow Controls") + "\n\n")

	c.WriteString(sectionTitle.Render("  Navigation") + "\n")
	helpLine := func(key, desc string) string {
		return fmt.Sprintf("    %s  %s\n", keyStyle.Render(fmt.Sprintf("%-12s", key)), dimStyle.Render(desc))
	}
	c.WriteString(helpLine("h", "Home"))
	c.WriteString(helpLine("o", "Repo overview"))
	c.WriteString(helpLine("m", "Modules / packages"))
	c.WriteString(helpLine("y", "Memory pool"))
	c.WriteString(helpLine("p", "Plans"))
	c.WriteString(helpLine("r", "Runs"))
	c.WriteString(helpLine("a", "Adapters"))
	c.WriteString(helpLine("?", "Help"))
	c.WriteString(helpLine("tab", "Next view"))
	c.WriteString(helpLine("shift+tab", "Previous view"))
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Actions") + "\n")
	c.WriteString(helpLine("s", "Scan workspace"))
	c.WriteString(helpLine("g", "Refresh module graph"))
	c.WriteString(helpLine("n", "New plan (enter goal)"))
	c.WriteString(helpLine("x", "Execute current plan"))
	c.WriteString(helpLine("↑/↓ or j/k", "Navigate lists"))
	c.WriteString(helpLine("q", "Quit"))
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Workflow") + "\n")
	c.WriteString(dimStyle.Render("    1. Scan your workspace (s) to detect modules and build the graph") + "\n")
	c.WriteString(dimStyle.Render("    2. Review modules (m) and memory (y) to understand the codebase") + "\n")
	c.WriteString(dimStyle.Render("    3. Create a plan (n) with a natural language goal") + "\n")
	c.WriteString(dimStyle.Render("    4. Review the plan in Plans (p) — check targets and risks") + "\n")
	c.WriteString(dimStyle.Render("    5. Execute (x) to run via the selected adapter") + "\n")
	c.WriteString(dimStyle.Render("    6. Check run history (r) and memory (y) for results") + "\n")

	return style.Render(c.String())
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
			keyStyle.Render("n") + helpStyle.Render(":plan"),
			keyStyle.Render("x") + helpStyle.Render(":run"),
			keyStyle.Render("tab") + helpStyle.Render(":nav"),
			keyStyle.Render("?") + helpStyle.Render(":help"),
		}
	}

	bar := "  " + strings.Join(keys, "  ")

	status := ""
	if m.statusMsg != "" {
		status = dimStyle.Render("  " + m.statusMsg)
	}

	viewTag := dimStyle.Render(fmt.Sprintf("  [%s]", viewNames[m.currentView]))

	return footerStyle.Width(w).Render(bar + status + viewTag)
}

// --- Tea commands ---

func doScan(a *app.App) tea.Cmd {
	return func() tea.Msg {
		profile, err := repo.Scan(a.RepoRoot)
		if err != nil {
			return scanDoneMsg{profile: models.RepoProfile{Name: "scan failed"}}
		}

		builder := graph.NewBuilder(a.RepoRoot)
		moduleGraph := builder.Build()

		enricher := introspect.NewManifestEnricher()
		for i := range moduleGraph.Modules {
			_ = enricher.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		structScanner := introspect.NewStructureScanner()
		for i := range moduleGraph.Modules {
			_ = structScanner.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		// AST-backed introspection
		astIntrospector := introspect.NewASTIntrospector()
		introspections := make(map[string]*introspect.ModuleIntrospection)
		for i := range moduleGraph.Modules {
			m := &moduleGraph.Modules[i]
			intro, _ := astIntrospector.IntrospectModule(a.RepoRoot, m)
			if intro != nil && intro.FilesAnalyzed > 0 {
				introspections[m.Path] = intro
				astIntrospector.EnrichModuleFromResult(m, intro)
			}
		}

		// Domain extraction
		moduleSymbols := make(map[string][]string)
		moduleImports := make(map[string][]string)
		for path, intro := range introspections {
			for _, sym := range intro.ExportedSymbols {
				moduleSymbols[path] = append(moduleSymbols[path], sym.Name)
			}
			moduleImports[path] = intro.AllImports
		}
		domainExtractor := domains.NewExtractor()
		scoredDomains := domainExtractor.Extract(moduleGraph, moduleSymbols, moduleImports)
		for i := range moduleGraph.Modules {
			m := &moduleGraph.Modules[i]
			if kws, ok := scoredDomains[m.Path]; ok {
				m.DomainKeywords = nil
				for _, kw := range kws {
					if len(m.DomainKeywords) >= 15 {
						break
					}
					m.DomainKeywords = append(m.DomainKeywords, kw.Normalized)
				}
			}
		}

		// Architecture synthesis
		synth := synthesis.New()
		archSummary := synth.Synthesize(moduleGraph, profile, scoredDomains)

		profile.ModuleCount = len(moduleGraph.Modules)
		profile.Ecosystems = moduleGraph.Ecosystems()

		var mem models.RepoMemory
		if a.Store != nil {
			_ = a.Store.SaveRepoProfile(profile)
			_ = a.Store.SaveModuleGraph(moduleGraph)

			memStore := memory.New(a.Store, a.RepoRoot)
			_ = memStore.Refresh(moduleGraph, profile, archSummary.Format())
			mem, _ = memStore.GetSnapshot()
		}

		return scanDoneMsg{profile: profile, graph: moduleGraph, memory: mem}
	}
}

func doPlan(a *app.App, goal string, st *state.AppState) tea.Cmd {
	return func() tea.Msg {
		profile := models.RepoProfile{Path: a.RepoRoot, Name: "workspace"}
		if st.Profile != nil {
			profile = *st.Profile
		}

		p := planner.New(a.Registry)
		input := planner.PlanInput{
			Goal:          goal,
			Profile:       profile,
			PolicyRequire: a.Config.Policy.RequireApproval,
		}
		if st.Graph != nil {
			input.Graph = st.Graph
		}
		if st.Memory != nil {
			input.Memory = st.Memory
		}

		plan := p.CreatePlanWithContext(input)
		if a.Store != nil {
			_ = a.Store.SavePlan(plan)
		}
		return planDoneMsg{plan: plan}
	}
}

func doRun(a *app.App, plan models.Plan) tea.Cmd {
	return func() tea.Msg {
		if a.Store == nil {
			_ = a.EnsureStore()
		}
		runner := runs.New(a.Store, a.Registry)
		run, _ := runner.Execute(context.Background(), &plan)

		if a.Store != nil {
			memStore := memory.New(a.Store, a.RepoRoot)
			_ = memStore.RecordRunResult(plan.Goal, plan.Adapter, run.Status == models.RunStatusDone)
		}

		return runDoneMsg{run: run, plan: plan}
	}
}

func doLoadData(a *app.App) tea.Cmd {
	return func() tea.Msg {
		var plans []models.Plan
		var runsList []models.Run
		if a.Store != nil {
			plans, _ = a.Store.ListPlans(50)
			runsList, _ = a.Store.ListRuns(50)
		}
		return loadDataMsg{plans: plans, runs: runsList}
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
