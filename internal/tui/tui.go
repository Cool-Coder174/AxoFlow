package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/chat"
	"github.com/axoflow/axoflow/internal/cursoragent"
	"github.com/axoflow/axoflow/internal/llm"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/domains"
	"github.com/axoflow/axoflow/internal/repo/introspect"
	"github.com/axoflow/axoflow/internal/repo/synthesis"
	"github.com/axoflow/axoflow/internal/state"
	"github.com/axoflow/axoflow/internal/workflow"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type viewID int

const (
	viewChat viewID = iota
	viewOverview
	viewModules
	viewMemory
	viewPlans
	viewRuns
	viewAdapters
	viewSettings
	viewHelp
	viewCount
)

var viewNames = map[viewID]string{
	viewChat:     "Chat",
	viewOverview: "Overview",
	viewModules:  "Modules",
	viewMemory:   "Memory",
	viewPlans:    "Plans",
	viewRuns:     "Runs",
	viewAdapters: "Adapters",
	viewSettings: "Settings",
	viewHelp:     "Help",
}

var viewKeys = map[viewID]string{
	viewChat:     "c",
	viewOverview: "o",
	viewModules:  "m",
	viewMemory:   "y",
	viewPlans:    "p",
	viewRuns:     "r",
	viewAdapters: "d",
	viewSettings: ";",
	viewHelp:     "?",
}

// --- Messages ---

type scanDoneMsg struct {
	profile models.RepoProfile
	graph   models.ModuleGraph
	memory  models.RepoMemory
}
type planDoneMsg struct{ plan models.Plan }
type approveDoneMsg struct {
	plan models.Plan
	err  error
}
type runDoneMsg struct {
	run  models.Run
	plan models.Plan
	err  error
}
type loadDataMsg struct {
	plans []models.Plan
	runs  []models.Run
}
type llmResponseMsg struct {
	content string
	err     error
}
type llmStreamStartMsg struct {
	ch <-chan llm.StreamChunk
}
type llmStreamChunkMsg struct {
	chunk llm.StreamChunk
}
type tickMsg struct{}

// --- Model ---

type Model struct {
	app         *app.App
	state       *state.AppState
	width       int
	height      int
	currentView viewID
	adapterInfo []adapterStatus
	scanning    bool
	planning    bool
	approving   bool
	running     bool
	dryRunNext  bool
	statusMsg   string
	lastError   string
	scrollY     int

	// Mode system
	mode InputMode

	// Chat state
	chatEngine       *chat.Engine
	chatInput        string
	chatStreaming    bool
	chatStreamBuf    string
	chatScrollOffset int
	chatCancel       context.CancelFunc
	streamCh         <-chan llm.StreamChunk

	// Workspace picker
	wsInput         string
	wsInputError    string
	wsCompletions   []string
	wsCompletionIdx int

	// Plan goal input
	planGoalInput string
}

type adapterStatus struct {
	name    string
	display string
	found   bool
	caps    []adapters.Capability
	health  adapters.Health
}

func initialModel(a *app.App) Model {
	chatEng := chat.New(a.LLMRegistry)
	chatEng.AddWelcome(a.RepoRoot)
	chatEng.SetContext(nil, nil, nil, a.RepoRoot)

	m := Model{
		app:         a,
		state:       state.New(),
		currentView: viewChat,
		mode:        NavigationMode,
		chatEngine:  chatEng,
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
		m.chatEngine.SetContext(m.state.Profile, m.state.Graph, m.state.Memory, m.app.WorkspaceMgr.ActivePath())
		notice := fmt.Sprintf("Scan complete — %d modules, %d notes", len(msg.graph.Modules), len(msg.memory.Notes))
		m.chatEngine.AddSystemNotice(notice)
		m.statusMsg = notice
		m.chatScrollOffset = 0
		return m, nil

	case planDoneMsg:
		m.planning = false
		m.state.SetCurrentPlan(msg.plan)
		m.state.Plans = append([]models.Plan{msg.plan}, m.state.Plans...)
		m.chatEngine.AddSystemNotice(fmt.Sprintf("Plan created: %s (%d steps)", msg.plan.Goal, len(msg.plan.Steps)))
		m.statusMsg = "Plan hatched"
		m.chatScrollOffset = 0
		return m, nil

	case approveDoneMsg:
		m.approving = false
		if msg.err != nil {
			m.lastError = msg.err.Error()
			m.statusMsg = "Action failed: " + msg.err.Error()
			m.chatEngine.AddSystemNotice("Action failed: " + msg.err.Error())
			return m, doLoadData(m.app)
		}
		m.state.SetCurrentPlan(msg.plan)
		verb := "Approved"
		if msg.plan.Status == models.PlanStatusRejected {
			verb = "Rejected"
		}
		m.statusMsg = fmt.Sprintf("%s %s", verb, msg.plan.ID[:8])
		m.chatEngine.AddSystemNotice(fmt.Sprintf("%s plan %s (digest %s)", verb, msg.plan.ID[:8], truncate(msg.plan.Digest, 12)))
		return m, doLoadData(m.app)

	case runDoneMsg:
		m.running = false
		if msg.err != nil {
			m.lastError = msg.err.Error()
		}
		m.state.SetCurrentRun(msg.run)
		m.state.CurrentPlan = &msg.plan
		m.state.Runs = append([]models.Run{msg.run}, m.state.Runs...)
		notice := fmt.Sprintf("Run %s — %s", short(msg.run.ID), msg.run.Status)
		if msg.run.Reason != "" {
			notice += " (" + string(msg.run.Reason) + ")"
		}
		if msg.run.ChangesMayExist {
			notice += " · changes_may_exist: inspect working tree"
		}
		m.chatEngine.AddSystemNotice(notice)
		m.statusMsg = notice
		m.chatScrollOffset = 0
		return m, doLoadData(m.app)

	case loadDataMsg:
		m.state.Plans = msg.plans
		m.state.Runs = msg.runs
		return m, nil

	case llmResponseMsg:
		m.chatStreaming = false
		m.chatStreamBuf = ""
		m.streamCh = nil
		if msg.err != nil {
			m.chatEngine.AddAssistantMessage("Error: " + msg.err.Error())
		} else {
			m.chatEngine.AddAssistantMessage(msg.content)
		}
		m.chatScrollOffset = 0
		return m, nil

	case llmStreamStartMsg:
		m.streamCh = msg.ch
		return m, waitForStreamChunk(msg.ch)

	case llmStreamChunkMsg:
		if msg.chunk.Error != nil {
			m.chatStreaming = false
			m.chatEngine.AddAssistantMessage(m.chatStreamBuf + "\n[stream error: " + msg.chunk.Error.Error() + "]")
			m.chatStreamBuf = ""
			m.streamCh = nil
			m.chatScrollOffset = 0
			return m, nil
		}
		m.chatStreamBuf += msg.chunk.Content
		if msg.chunk.Done {
			m.chatStreaming = false
			m.chatEngine.AddAssistantMessage(m.chatStreamBuf)
			m.chatStreamBuf = ""
			m.streamCh = nil
			m.chatScrollOffset = 0
			return m, nil
		}
		// Chain: read next chunk
		if m.streamCh != nil {
			return m, waitForStreamChunk(m.streamCh)
		}
		return m, nil

	case tickMsg:
		return m, nil
	}

	return m, nil
}

// --- Key Handling ---

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case ChatInputMode:
		return m.handleChatInputKey(msg)
	case WorkspacePickerMode:
		return m.handleWorkspaceKey(msg)
	case PlanGoalMode:
		return m.handlePlanGoalKey(msg)
	default:
		return m.handleNavigationKey(msg)
	}
}

func (m Model) handleNavigationKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "/", "i":
		m.mode = ChatInputMode
		m.currentView = viewChat
		return m, nil

	case "a":
		m.mode = WorkspacePickerMode
		m.wsInput = ""
		m.wsInputError = ""
		m.statusMsg = "Enter workspace path…"
		return m, nil

	case "tab":
		m.currentView = (m.currentView + 1) % viewCount
		m.scrollY = 0
		return m, nil

	case "shift+tab":
		m.currentView = (m.currentView - 1 + viewCount) % viewCount
		m.scrollY = 0
		return m, nil

	case "c":
		m.currentView = viewChat
		m.scrollY = 0
		return m, nil

	case "h":
		m.currentView = viewChat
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

	case "d":
		m.currentView = viewAdapters
		m.refreshAdapters()
		m.scrollY = 0
		return m, nil

	case ";":
		m.currentView = viewSettings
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
		m.mode = PlanGoalMode
		m.planGoalInput = ""
		m.statusMsg = "Enter goal for new plan…"
		return m, nil

	case "A":
		// The selected plan becomes the current plan. Approval binds the
		// canonical digest and repository snapshot to it; only after this
		// does 'x' or 'X' produce an execution. Uppercase to avoid
		// colliding with lowercase 'a' (add workspace).
		if plan := m.selectionAsCurrentPlan(); plan != nil && !m.approving {
			m.approving = true
			m.statusMsg = fmt.Sprintf("Approving %s…", short(plan.ID))
			return m, doApprove(m.app, plan.ID)
		}
		m.statusMsg = "No plan selected — press 'n' to create one"

	case "R":
		if plan := m.selectionAsCurrentPlan(); plan != nil && !m.approving {
			m.approving = true
			m.statusMsg = fmt.Sprintf("Rejecting %s…", short(plan.ID))
			return m, doReject(m.app, plan.ID)
		}
		m.statusMsg = "No plan selected"

	case "x":
		// Live execution of the current plan. Refuses if the plan is not
		// approved; the workflow service returns a typed error that we
		// surface in the status bar.
		if plan := m.selectionAsCurrentPlan(); plan != nil && !m.running {
			m.running = true
			m.dryRunNext = false
			m.statusMsg = "Executing (live)…"
			return m, doRun(m.app, *plan, false)
		}
		m.statusMsg = "No plan selected"

	case "X":
		// Dry-run: previews the invocation without spawning the agent.
		if plan := m.selectionAsCurrentPlan(); plan != nil && !m.running {
			m.running = true
			m.dryRunNext = true
			m.statusMsg = "Executing (dry-run)…"
			return m, doRun(m.app, *plan, true)
		}
		m.statusMsg = "No plan selected"

	case "g":
		if !m.scanning {
			m.scanning = true
			m.statusMsg = "Refreshing graph…"
			return m, doScan(m.app)
		}

	case "up", "k":
		m.handleListNav(-1)
		return m, nil

	case "down", "j":
		m.handleListNav(1)
		return m, nil
	}
	return m, nil
}

func (m *Model) handleListNav(delta int) {
	switch m.currentView {
	case viewChat:
		// delta < 0 → up key → scroll up (increase offset from bottom).
		// delta > 0 → down key → scroll down (decrease offset, min 0).
		m.chatScrollOffset -= delta
		if m.chatScrollOffset < 0 {
			m.chatScrollOffset = 0
		}
		return
	case viewModules:
		m.state.SelectedModule += delta
		if m.state.SelectedModule < 0 {
			m.state.SelectedModule = 0
		}
		if m.state.Graph != nil && m.state.SelectedModule >= len(m.state.Graph.Modules) {
			m.state.SelectedModule = len(m.state.Graph.Modules) - 1
		}
	case viewPlans:
		m.state.SelectedPlan += delta
		if m.state.SelectedPlan < 0 {
			m.state.SelectedPlan = 0
		}
		if m.state.SelectedPlan >= len(m.state.Plans) {
			m.state.SelectedPlan = len(m.state.Plans) - 1
		}
	case viewRuns:
		m.state.SelectedRun += delta
		if m.state.SelectedRun < 0 {
			m.state.SelectedRun = 0
		}
		if m.state.SelectedRun >= len(m.state.Runs) {
			m.state.SelectedRun = len(m.state.Runs) - 1
		}
	default:
		m.scrollY += delta
		if m.scrollY < 0 {
			m.scrollY = 0
		}
	}
}

func (m Model) handleChatInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		text := strings.TrimSpace(m.chatInput)
		m.chatInput = ""
		if text == "" {
			return m, nil
		}
		m.chatScrollOffset = 0
		return m.processChatMessage(text)

	case "ctrl+j":
		m.chatInput += "\n"
		return m, nil

	case "esc":
		m.mode = NavigationMode
		m.chatInput = ""
		m.statusMsg = ""
		return m, nil

	case "backspace":
		runes := []rune(m.chatInput)
		if len(runes) > 0 {
			m.chatInput = string(runes[:len(runes)-1])
		}
		return m, nil

	default:
		k := msg.String()
		// Accept printable single characters (handles multi-byte Unicode correctly).
		if len([]rune(k)) == 1 {
			m.chatInput += k
		}
		return m, nil
	}
}

func (m Model) handleWorkspaceKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		path := strings.TrimSpace(m.wsInput)
		if path == "" {
			m.mode = NavigationMode
			m.statusMsg = ""
			return m, nil
		}
		if err := m.app.WorkspaceMgr.AddAndSelect(path); err != nil {
			m.wsInputError = err.Error()
			return m, nil
		}
		m.app.RepoRoot = m.app.WorkspaceMgr.ActivePath()
		m.mode = NavigationMode
		m.wsInput = ""
		m.wsInputError = ""
		m.wsCompletions = nil
		m.statusMsg = fmt.Sprintf("Workspace: %s", m.app.WorkspaceMgr.ActivePath())
		_ = m.app.SaveConfig()
		m.scanning = true
		return m, doScan(m.app)

	case "tab":
		completions := computePathCompletions(m.wsInput)
		if len(completions) > 0 {
			if len(m.wsCompletions) == 0 || !strSliceEqual(m.wsCompletions, completions) {
				m.wsCompletions = completions
				m.wsCompletionIdx = 0
			} else {
				m.wsCompletionIdx = (m.wsCompletionIdx + 1) % len(m.wsCompletions)
			}
			m.wsInput = m.wsCompletions[m.wsCompletionIdx]
			m.wsInputError = ""
		}
		return m, nil

	case "esc":
		m.mode = NavigationMode
		m.wsInput = ""
		m.wsInputError = ""
		m.wsCompletions = nil
		m.statusMsg = ""
		return m, nil

	case "backspace":
		runes := []rune(m.wsInput)
		if len(runes) > 0 {
			m.wsInput = string(runes[:len(runes)-1])
		}
		m.wsInputError = ""
		m.wsCompletions = nil
		return m, nil

	default:
		k := msg.String()
		if len([]rune(k)) == 1 {
			m.wsInput += k
			m.wsInputError = ""
			m.wsCompletions = nil
		}
		return m, nil
	}
}

func (m Model) handlePlanGoalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		goal := strings.TrimSpace(m.planGoalInput)
		m.planGoalInput = ""
		m.mode = NavigationMode
		if goal != "" {
			m.planning = true
			m.statusMsg = "Hatching plan…"
			return m, doPlan(m.app, goal, m.state)
		}
		m.statusMsg = "Plan cancelled"
		return m, nil

	case "esc":
		m.mode = NavigationMode
		m.planGoalInput = ""
		m.statusMsg = ""
		return m, nil

	case "backspace":
		runes := []rune(m.planGoalInput)
		if len(runes) > 0 {
			m.planGoalInput = string(runes[:len(runes)-1])
		}
		return m, nil

	default:
		k := msg.String()
		if len([]rune(k)) == 1 {
			m.planGoalInput += k
		}
		return m, nil
	}
}

// processChatMessage handles a submitted chat message.
func (m Model) processChatMessage(text string) (Model, tea.Cmd) {
	ctx := context.Background()
	_, action, needsLLM := m.chatEngine.ProcessMessage(ctx, text)

	if action != nil {
		return m.executeChatAction(action)
	}

	if needsLLM {
		m.chatStreaming = true
		m.chatStreamBuf = ""
		return m, startLLMStream(m.app.LLMRegistry, m.chatEngine.BuildLLMRequest())
	}

	return m, nil
}

func (m Model) executeChatAction(action *chat.Action) (Model, tea.Cmd) {
	switch action.Kind {
	case chat.ActionScan:
		if !m.scanning {
			m.scanning = true
			m.chatEngine.AddSystemNotice("Starting workspace scan…")
			return m, doScan(m.app)
		}
		m.chatEngine.AddAssistantMessage("Scan already in progress.")

	case chat.ActionPlan:
		goal := ""
		if action.Payload != nil {
			goal = action.Payload["goal"]
		}
		if goal != "" && !m.planning {
			m.planning = true
			m.chatEngine.AddSystemNotice(fmt.Sprintf("Creating plan for: %s", goal))
			return m, doPlan(m.app, goal, m.state)
		}
		m.chatEngine.AddAssistantMessage("Please provide a goal for the plan.")

	case chat.ActionRun:
		if plan := m.selectionAsCurrentPlan(); plan != nil && !m.running {
			m.running = true
			m.chatEngine.AddSystemNotice("Executing current plan (dry-run for safety in chat mode)…")
			return m, doRun(m.app, *plan, true)
		}
		m.chatEngine.AddAssistantMessage("No plan to run. Create one first with 'plan <goal>', then press 'a' to approve.")

	case chat.ActionShowModules:
		m.currentView = viewModules
		m.chatEngine.AddSystemNotice("Switched to Modules view.")

	case chat.ActionShowOverview:
		m.currentView = viewOverview
		m.chatEngine.AddSystemNotice("Switched to Overview.")

	case chat.ActionShowMemory:
		m.currentView = viewMemory
		m.chatEngine.AddSystemNotice("Switched to Memory view.")

	case chat.ActionShowArchitecture:
		if m.state.Memory != nil && m.state.Memory.ArchitectureSummary != "" {
			m.chatEngine.AddAssistantMessage(m.state.Memory.ArchitectureSummary)
		} else {
			m.chatEngine.AddAssistantMessage("No architecture data yet. Run 'scan' first.")
		}

	case chat.ActionShowAdapters:
		m.refreshAdapters()
		m.currentView = viewAdapters
		m.chatEngine.AddSystemNotice("Switched to Adapters view.")

	case chat.ActionShowRelations:
		if m.state.Graph != nil && len(m.state.Graph.Edges) > 0 {
			var rel strings.Builder
			rel.WriteString("Module relationships:\n")
			for _, e := range m.state.Graph.Edges {
				tag := ""
				if e.IsLocal {
					tag = " (local)"
				}
				rel.WriteString(fmt.Sprintf("  %s → %s%s\n", e.From, e.To, tag))
			}
			m.chatEngine.AddAssistantMessage(rel.String())
		} else {
			m.chatEngine.AddAssistantMessage("No dependency edges found. Run 'scan' first.")
		}

	case chat.ActionSwitchWorkspace:
		if action.Payload != nil {
			if path, ok := action.Payload["path"]; ok {
				if err := m.app.WorkspaceMgr.SelectByPath(path); err != nil {
					m.chatEngine.AddAssistantMessage("Workspace not found: " + path + ". Use 'a' to add it first.")
				} else {
					m.app.RepoRoot = m.app.WorkspaceMgr.ActivePath()
					m.chatEngine.AddSystemNotice("Switched to workspace: " + m.app.WorkspaceMgr.ActivePath())
					_ = m.app.SaveConfig()
					m.scanning = true
					return m, doScan(m.app)
				}
			}
		}

	case chat.ActionAddWorkspace:
		m.mode = WorkspacePickerMode
		m.wsInput = ""
		if action.Payload != nil {
			if path, ok := action.Payload["path"]; ok {
				m.wsInput = path
			}
		}

	case chat.ActionSetProvider:
		if action.Payload != nil {
			if provider, ok := action.Payload["provider"]; ok {
				if err := m.app.LLMRegistry.SetActive(provider, ""); err != nil {
					m.chatEngine.AddAssistantMessage("Provider not available: " + provider)
				} else {
					p, mdl := m.app.LLMRegistry.Active()
					m.chatEngine.AddSystemNotice(fmt.Sprintf("Provider: %s, Model: %s", p.DisplayName(), mdl))
					_ = m.app.SaveConfig()
				}
			}
		}

	case chat.ActionShowHelp:
		m.currentView = viewHelp
		m.chatEngine.AddSystemNotice("Showing help.")

	case chat.ActionRefreshGraph:
		if !m.scanning {
			m.scanning = true
			m.chatEngine.AddSystemNotice("Refreshing module graph…")
			return m, doScan(m.app)
		}
	}

	return m, nil
}

// --- View ---

func (m Model) View() string {
	if m.width == 0 {
		return "  Loading AxoFlow…"
	}

	w := m.width
	if w > 160 {
		w = 160
	}

	var sections []string
	sections = append(sections, m.renderTopBar(w))
	sections = append(sections, m.renderTabs(w))
	sections = append(sections, m.renderCurrentView(w))
	sections = append(sections, m.renderBottomBar(w))

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Left, lipgloss.Top,
		strings.Join(sections, "\n"),
	)
}

func (m Model) renderCurrentView(w int) string {
	contentHeight := m.height - 6
	if contentHeight < 10 {
		contentHeight = 10
	}

	// Workspace picker overlay
	if m.mode == WorkspacePickerMode {
		return lipgloss.NewStyle().MaxHeight(contentHeight).Width(w).Render(
			m.renderWorkspacePickerOverlay(w),
		)
	}

	var content string
	switch m.currentView {
	case viewChat:
		content = m.renderChatView(w)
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
	case viewSettings:
		content = m.renderSettingsView(w)
	case viewHelp:
		content = m.renderHelpView(w)
	}

	return lipgloss.NewStyle().
		MaxHeight(contentHeight).
		Width(w).
		Render(content)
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
			if len(mod.Tags) > 0 {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    tags: %s", strings.Join(mod.Tags, ", "))) + "\n")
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

	if m.mode == PlanGoalMode {
		inputLine := lipgloss.NewStyle().Foreground(cyan).Render(m.planGoalInput + "█")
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
			if p.Digest != "" {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    digest:  %s", truncate(p.Digest, 16))) + "\n")
			}
			if p.Status == models.PlanStatusApproved || p.ApprovedDigest != "" {
				approvedNote := "approved"
				if p.ApprovedDigest != p.Digest {
					approvedNote = statusErr.Render("digest mismatch") + " (tampered after approval)"
				}
				c.WriteString(dimStyle.Render("    approval: ") + approvedNote + "\n")
				if p.RepoHead != "" {
					dirty := ""
					if p.RepoDirty {
						dirty = " (dirty)"
					}
					c.WriteString(dimStyle.Render(fmt.Sprintf("    head:     %s%s", short(p.RepoHead), dirty)) + "\n")
				}
			}
			if len(p.TargetPaths) > 0 {
				c.WriteString(dimStyle.Render(fmt.Sprintf("    paths:   %s", strings.Join(p.TargetPaths, ", "))) + "\n")
			} else if len(p.TargetModules) > 0 {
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
			c.WriteString(dimStyle.Render("    Keys: A=approve  R=reject  X=dry-run  x=execute (live)") + "\n")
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

	// LLM Providers section
	c.WriteString(sectionTitle.Render("  LLM Providers") + "\n\n")
	for _, p := range m.app.LLMRegistry.All() {
		icon := statusErr.Render("○")
		statusText := statusErr.Render("no key")
		if p.Available() {
			icon = statusOK.Render("●")
			statusText = statusOK.Render("ready")
		}
		activeTag := ""
		if p.Name() == m.app.LLMRegistry.ActiveName() {
			activeTag = selectedStyle.Render(" ◀ active")
		}

		c.WriteString(fmt.Sprintf("  %s %s  %s%s\n", icon, valueStyle.Render(p.DisplayName()), statusText, activeTag))
		c.WriteString(dimStyle.Render(fmt.Sprintf("    models: %s", strings.Join(p.Models(), ", "))) + "\n")
		c.WriteString("\n")
	}

	return style.Render(c.String())
}

// --- Help View ---

func (m Model) renderHelpView(w int) string {
	style := panelStyle.Width(w - 2)
	var c strings.Builder
	c.WriteString(labelStyle.Render("⟡ AxoFlow Controls") + "\n\n")

	helpLine := func(key, desc string) string {
		return fmt.Sprintf("    %s  %s\n", keyStyle.Render(fmt.Sprintf("%-12s", key)), dimStyle.Render(desc))
	}

	c.WriteString(sectionTitle.Render("  Navigation (NAV mode)") + "\n")
	c.WriteString(helpLine("c / h", "Chat (home)"))
	c.WriteString(helpLine("/  or  i", "Focus chat input"))
	c.WriteString(helpLine("o", "Repo overview"))
	c.WriteString(helpLine("m", "Modules / packages"))
	c.WriteString(helpLine("y", "Memory pool"))
	c.WriteString(helpLine("p", "Plans"))
	c.WriteString(helpLine("r", "Runs"))
	c.WriteString(helpLine("d", "Adapters / providers"))
	c.WriteString(helpLine(";", "Settings / config"))
	c.WriteString(helpLine("?", "Help"))
	c.WriteString(helpLine("tab", "Next view"))
	c.WriteString(helpLine("shift+tab", "Previous view"))
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Actions (NAV mode)") + "\n")
	c.WriteString(helpLine("a", "Add workspace path (with tab completion)"))
	c.WriteString(helpLine("s", "Scan workspace"))
	c.WriteString(helpLine("g", "Refresh module graph"))
	c.WriteString(helpLine("n", "New plan (enter goal)"))
	c.WriteString(helpLine("A", "Approve highlighted plan (binds digest + git snapshot)"))
	c.WriteString(helpLine("R", "Reject highlighted plan"))
	c.WriteString(helpLine("X", "Dry-run highlighted plan (no agent spawn)"))
	c.WriteString(helpLine("x", "Execute highlighted plan (live)"))
	c.WriteString(helpLine("↑/↓ or j/k", "Navigate lists / scroll"))
	c.WriteString(helpLine("q", "Quit"))
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  MVP Journey") + "\n")
	c.WriteString(dimStyle.Render("    1. Press 's' to scan the workspace") + "\n")
	c.WriteString(dimStyle.Render("    2. Press 'n' and enter a goal to hatch a plan") + "\n")
	c.WriteString(dimStyle.Render("    3. Press 'p' to view plans; highlight one with j/k") + "\n")
	c.WriteString(dimStyle.Render("    4. Press 'A' to approve; 'X' to dry-run; 'x' to execute live") + "\n")
	c.WriteString(dimStyle.Render("    5. Press 'r' to review run status; refuses if digest or snapshot drifts") + "\n")
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Chat Input Mode") + "\n")
	c.WriteString(helpLine("enter", "Send message"))
	c.WriteString(helpLine("ctrl+j", "Insert newline (multiline input)"))
	c.WriteString(helpLine("esc", "Back to NAV mode"))
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Workspace Picker") + "\n")
	c.WriteString(helpLine("tab", "Autocomplete directory path"))
	c.WriteString(helpLine("enter", "Confirm and add workspace"))
	c.WriteString(helpLine("esc", "Cancel"))
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  Chat Commands") + "\n")
	c.WriteString(dimStyle.Render("    scan                 — scan workspace") + "\n")
	c.WriteString(dimStyle.Render("    plan <goal>          — create a plan") + "\n")
	c.WriteString(dimStyle.Render("    show modules         — view modules") + "\n")
	c.WriteString(dimStyle.Render("    show architecture    — architecture summary") + "\n")
	c.WriteString(dimStyle.Render("    show relationships   — dependency edges") + "\n")
	c.WriteString(dimStyle.Render("    use ollama           — switch LLM provider") + "\n")
	c.WriteString(dimStyle.Render("    switch workspace /p  — change workspace") + "\n")
	c.WriteString(dimStyle.Render("    help                 — show help") + "\n")
	c.WriteString("\n")

	c.WriteString(sectionTitle.Render("  LLM Providers") + "\n")
	c.WriteString(dimStyle.Render("    Set env vars to enable cloud providers:") + "\n")
	c.WriteString(dimStyle.Render("      ANTHROPIC_API_KEY  — Anthropic Claude") + "\n")
	c.WriteString(dimStyle.Render("      OPENAI_API_KEY     — OpenAI") + "\n")
	c.WriteString(dimStyle.Render("      GEMINI_API_KEY     — Google Gemini") + "\n")
	c.WriteString(dimStyle.Render("      GROK_API_KEY       — Grok / xAI") + "\n")
	c.WriteString(dimStyle.Render("    Ollama auto-detected at localhost:11434") + "\n")

	return style.Render(c.String())
}

// --- Tea commands ---

// workflowService returns a service bound to the current app configuration.
// A helper isolates the wiring so every command that needs it does not
// have to re-derive the same construction each time. Errors returned by
// New are only for programmer errors (nil store) that cannot happen here
// because EnsureStore is called at startup.
func workflowService(a *app.App) *workflow.Service {
	svc, _ := workflow.New(a.Store, a.Registry, a.RepoRoot, a.Config.Policy.RequireApproval)
	return svc
}

func doScan(a *app.App) tea.Cmd {
	return func() tea.Msg {
		if a.Store == nil {
			_ = a.EnsureStore()
		}
		svc := workflowService(a)
		if svc == nil {
			return scanDoneMsg{profile: models.RepoProfile{Name: "scan failed: store unavailable"}}
		}
		result, err := svc.Scan(context.Background())
		if err != nil {
			return scanDoneMsg{profile: models.RepoProfile{Name: "scan failed: " + err.Error()}}
		}

		enricher := introspect.NewManifestEnricher()
		for i := range result.Graph.Modules {
			_ = enricher.EnrichModule(a.RepoRoot, &result.Graph.Modules[i])
		}

		structScanner := introspect.NewStructureScanner()
		for i := range result.Graph.Modules {
			_ = structScanner.EnrichModule(a.RepoRoot, &result.Graph.Modules[i])
		}

		astIntrospector := introspect.NewASTIntrospector()
		introspections := make(map[string]*introspect.ModuleIntrospection)
		for i := range result.Graph.Modules {
			m := &result.Graph.Modules[i]
			intro, _ := astIntrospector.IntrospectModule(a.RepoRoot, m)
			if intro != nil && intro.FilesAnalyzed > 0 {
				introspections[m.Path] = intro
				astIntrospector.EnrichModuleFromResult(m, intro)
			}
		}

		moduleSymbols := make(map[string][]string)
		moduleImports := make(map[string][]string)
		for path, intro := range introspections {
			for _, sym := range intro.ExportedSymbols {
				moduleSymbols[path] = append(moduleSymbols[path], sym.Name)
			}
			moduleImports[path] = intro.AllImports
		}
		domainExtractor := domains.NewExtractor()
		scoredDomains := domainExtractor.Extract(result.Graph, moduleSymbols, moduleImports)
		for i := range result.Graph.Modules {
			m := &result.Graph.Modules[i]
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

		synth := synthesis.New()
		archSummary := synth.Synthesize(result.Graph, result.Profile, scoredDomains)

		var mem models.RepoMemory
		if a.Store != nil {
			memStore := memory.New(a.Store, a.RepoRoot)
			_ = memStore.Refresh(result.Graph, result.Profile, archSummary.Format())
			mem, _ = memStore.GetSnapshot()
		}

		return scanDoneMsg{profile: result.Profile, graph: result.Graph, memory: mem}
	}
}

func doPlan(a *app.App, goal string, st *state.AppState) tea.Cmd {
	return func() tea.Msg {
		if a.Store == nil {
			_ = a.EnsureStore()
		}
		svc := workflowService(a)
		if svc == nil {
			return planDoneMsg{}
		}
		result := workflow.ScanResult{}
		if st.Profile != nil {
			result.Profile = *st.Profile
		}
		if st.Graph != nil {
			result.Graph = *st.Graph
		}
		plan, err := svc.CreatePlan(context.Background(), goal, result)
		if err != nil {
			// Surface the failure as a plan with a diagnostic goal string.
			return planDoneMsg{plan: models.Plan{Goal: "plan failed: " + err.Error()}}
		}
		return planDoneMsg{plan: plan}
	}
}

// doApprove approves the highlighted plan through the workflow service.
// The plan's canonical digest and repository snapshot are locked in so
// any subsequent tampering or repo drift will refuse execution.
func doApprove(a *app.App, planID string) tea.Cmd {
	return func() tea.Msg {
		svc := workflowService(a)
		if svc == nil {
			return approveDoneMsg{err: errors.New("workflow unavailable")}
		}
		plan, err := svc.ApprovePlan(context.Background(), planID)
		return approveDoneMsg{plan: plan, err: err}
	}
}

// doReject moves a plan to the rejected terminal state so it cannot be
// executed. Reason text is added as a risk note for later review.
func doReject(a *app.App, planID string) tea.Cmd {
	return func() tea.Msg {
		svc := workflowService(a)
		if svc == nil {
			return approveDoneMsg{err: errors.New("workflow unavailable")}
		}
		plan, err := svc.RejectPlan(context.Background(), planID, "rejected via TUI")
		return approveDoneMsg{plan: plan, err: err}
	}
}

func doRun(a *app.App, plan models.Plan, dryRun bool) tea.Cmd {
	return func() tea.Msg {
		if a.Store == nil {
			_ = a.EnsureStore()
		}
		svc := workflowService(a)
		if svc == nil {
			return runDoneMsg{plan: plan, err: errors.New("workflow unavailable")}
		}
		var runner workflow.Runner
		if plan.Adapter == cursoragent.AdapterName {
			runner = cursoragent.NewRunner(a.Store)
		} else {
			runner = workflow.NewAdapterRunner(a.Store, a.Registry)
		}
		run, err := svc.Execute(context.Background(), plan.ID, runner, workflow.ExecuteOptions{DryRun: dryRun})

		if a.Store != nil {
			memStore := memory.New(a.Store, a.RepoRoot)
			_ = memStore.RecordRunResult(plan.Goal, plan.Adapter, run.Status == models.RunStatusDone)
		}

		return runDoneMsg{run: run, plan: plan, err: err}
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

// startLLMStream begins an LLM streaming request and returns a message
// with the channel, enabling per-chunk updates in the TUI.
func startLLMStream(reg *llm.Registry, req llm.ChatRequest) tea.Cmd {
	return func() tea.Msg {
		provider, _ := reg.Active()
		if provider == nil {
			return llmResponseMsg{err: fmt.Errorf("no LLM provider active")}
		}

		ctx := context.Background()

		ch, err := provider.Stream(ctx, req)
		if err != nil {
			// Fall back to non-streaming
			resp, chatErr := provider.Chat(ctx, req)
			if chatErr != nil {
				return llmResponseMsg{err: chatErr}
			}
			return llmResponseMsg{content: resp.Content}
		}

		return llmStreamStartMsg{ch: ch}
	}
}

// waitForStreamChunk reads the next chunk from a stream channel.
// In Update, each non-final chunk triggers another waitForStreamChunk,
// creating a chain that delivers per-character streaming to the view.
func waitForStreamChunk(ch <-chan llm.StreamChunk) tea.Cmd {
	return func() tea.Msg {
		chunk, ok := <-ch
		if !ok {
			return llmStreamChunkMsg{chunk: llm.StreamChunk{Done: true}}
		}
		return llmStreamChunkMsg{chunk: chunk}
	}
}

func strSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}

// selectionAsCurrentPlan is the canonical way to derive "the plan the
// operator is acting on". Previously the TUI kept CurrentPlan separate
// from the selected row in the Plans view, which meant approve/run could
// operate on a plan the operator wasn't looking at. This helper unifies
// them: highlighted plan == current plan, always.
func (m *Model) selectionAsCurrentPlan() *models.Plan {
	if plan := m.state.SelectedPlanItem(); plan != nil {
		m.state.CurrentPlan = plan
		return plan
	}
	return m.state.CurrentPlan
}

// short returns the first 8 characters of an ID or the full string if
// shorter. It handles empty/short IDs without panicking.
func short(id string) string {
	if len(id) >= 8 {
		return id[:8]
	}
	return id
}
