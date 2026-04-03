package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// layoutDimensions holds computed layout sizes.
type layoutDimensions struct {
	totalW, totalH   int
	contentH         int
	leftW, centerW   int
	rightW           int
	showLeft, showRight bool
}

func computeLayout(w, h int) layoutDimensions {
	ld := layoutDimensions{
		totalW:    w,
		totalH:    h,
		contentH:  h - 6, // topBar + "\n" + tabs + "\n" + content + "\n" + bottomBar
		showLeft:  true,
		showRight: true,
	}
	if ld.contentH < 8 {
		ld.contentH = 8
	}

	maxW := w
	if maxW > 160 {
		maxW = 160
	}

	const minSidebar = 20
	const idealLeft = 22
	const idealRight = 26

	if maxW < 80 {
		ld.showLeft = false
		ld.showRight = false
		ld.centerW = maxW - 2
	} else if maxW < 110 {
		ld.showLeft = false
		ld.showRight = true
		ld.rightW = idealRight
		if ld.rightW > maxW/3 {
			ld.rightW = maxW / 3
		}
		if ld.rightW < minSidebar {
			ld.showRight = false
			ld.centerW = maxW - 2
		} else {
			ld.centerW = maxW - ld.rightW - 3
		}
	} else {
		ld.leftW = idealLeft
		ld.rightW = idealRight
		remaining := maxW - ld.leftW - ld.rightW - 4
		if remaining < 40 {
			ld.leftW = minSidebar
			remaining = maxW - ld.leftW - ld.rightW - 4
		}
		ld.centerW = remaining
	}

	return ld
}

func (m Model) renderTopBar(w int) string {
	providerName := "none"
	modelName := ""
	if p, mdl := m.app.LLMRegistry.Active(); p != nil {
		providerName = p.DisplayName()
		modelName = mdl
	}

	wsPath := m.app.WorkspaceMgr.ActivePath()
	if wsPath == "" {
		wsPath = m.app.RepoRoot
	}
	if len(wsPath) > 30 {
		wsPath = "…" + wsPath[len(wsPath)-29:]
	}

	logo := titleStyle.Render(" ><(((º> AxoFlow ")
	providerTag := dimStyle.Render(" ") + tagStyle.Render(providerName)
	if modelName != "" {
		providerTag += dimStyle.Render("/") + tagStyle.Render(modelName)
	}
	wsTag := dimStyle.Render("  ws:") + valueStyle.Render(wsPath)
	modeTag := modeBadgeStyle.Render(" " + m.mode.String() + " ")

	barContent := logo + providerTag + wsTag
	rightPad := w - lipgloss.Width(barContent) - lipgloss.Width(modeTag) - 2
	if rightPad < 1 {
		rightPad = 1
	}

	return topBarStyle.Width(w).Render(
		barContent + strings.Repeat(" ", rightPad) + modeTag,
	)
}

func (m Model) renderBottomBar(w int) string {
	var keys []string

	switch m.mode {
	case ChatInputMode:
		keys = []string{
			keyStyle.Render("enter") + helpStyle.Render(":send"),
			keyStyle.Render("ctrl+j") + helpStyle.Render(":newline"),
			keyStyle.Render("esc") + helpStyle.Render(":nav"),
		}
	case WorkspacePickerMode:
		keys = []string{
			keyStyle.Render("enter") + helpStyle.Render(":confirm"),
			keyStyle.Render("tab") + helpStyle.Render(":complete"),
			keyStyle.Render("esc") + helpStyle.Render(":cancel"),
		}
	case PlanGoalMode:
		keys = []string{
			keyStyle.Render("enter") + helpStyle.Render(":submit"),
			keyStyle.Render("esc") + helpStyle.Render(":cancel"),
		}
	default:
		keys = []string{
			keyStyle.Render("/") + helpStyle.Render(":chat"),
			keyStyle.Render("a") + helpStyle.Render(":workspace"),
			keyStyle.Render("s") + helpStyle.Render(":scan"),
			keyStyle.Render("n") + helpStyle.Render(":plan"),
			keyStyle.Render("x") + helpStyle.Render(":run"),
			keyStyle.Render("tab") + helpStyle.Render(":nav"),
			keyStyle.Render("?") + helpStyle.Render(":help"),
			keyStyle.Render("q") + helpStyle.Render(":quit"),
		}
	}

	bar := " " + strings.Join(keys, "  ")

	status := ""
	if m.statusMsg != "" {
		status = dimStyle.Render("  " + m.statusMsg)
	}

	viewTag := dimStyle.Render(fmt.Sprintf("  [%s]", viewNames[m.currentView]))

	return footerStyle.Width(w).Render(bar + status + viewTag)
}

// renderSidebarLeft renders the workspace list and quick actions.
func (m Model) renderSidebarLeft(w, h int) string {
	var sections []string

	// Workspaces
	ws := sectionTitle.Render("  Workspaces")
	var wsContent strings.Builder
	wsContent.WriteString(ws + "\n")
	for i, workspace := range m.app.WorkspaceMgr.Workspaces {
		prefix := "  "
		if i == m.app.WorkspaceMgr.ActiveIdx {
			prefix = selectedStyle.Render("▸ ")
		}
		name := workspace.Name
		if len(name) > w-4 {
			name = name[:w-5] + "…"
		}
		wsContent.WriteString(prefix + valueStyle.Render(name) + "\n")
	}
	if m.app.WorkspaceMgr.Count() == 0 {
		wsContent.WriteString(dimStyle.Render("  (none)") + "\n")
	}
	sections = append(sections, wsContent.String())

	// Quick actions
	actions := sectionTitle.Render("  Actions") + "\n"
	actions += dimStyle.Render("  [s] Scan") + "\n"
	actions += dimStyle.Render("  [n] Plan") + "\n"
	actions += dimStyle.Render("  [x] Run") + "\n"
	actions += dimStyle.Render("  [a] Add ws") + "\n"
	sections = append(sections, actions)

	content := strings.Join(sections, "\n")
	return sidebarStyle.Width(w).Height(h).Render(content)
}

// renderSidebarRight renders the adapter pond and provider status.
func (m Model) renderSidebarRight(w, h int) string {
	var sections []string

	// Adapter pond
	pond := sectionTitle.Render(" Adapters") + "\n"
	for _, a := range m.adapterInfo {
		icon := statusErr.Render("○")
		if a.found {
			switch a.health.Status {
			case "ok":
				icon = statusOK.Render("●")
			case "error":
				icon = statusWarn.Render("◑")
			default:
				icon = statusErr.Render("○")
			}
		}
		name := a.display
		if len(name) > w-6 {
			name = name[:w-7] + "…"
		}
		pond += fmt.Sprintf(" %s %s\n", icon, dimStyle.Render(name))
	}
	if len(m.adapterInfo) == 0 {
		pond += dimStyle.Render(" (no adapters)") + "\n"
	}
	sections = append(sections, pond)

	// LLM Provider status
	providerStatus := sectionTitle.Render(" Provider") + "\n"
	for _, p := range m.app.LLMRegistry.All() {
		icon := statusErr.Render("○")
		label := "missing key"
		if p.Available() {
			icon = statusOK.Render("●")
			label = "ready"
		}
		name := p.DisplayName()
		if len(name) > w-6 {
			name = name[:w-7] + "…"
		}
		providerStatus += fmt.Sprintf(" %s %s\n", icon, dimStyle.Render(name))
		_ = label
	}
	sections = append(sections, providerStatus)

	// Task status
	taskStatus := sectionTitle.Render(" Status") + "\n"
	if m.scanning {
		taskStatus += statusWarn.Render(" ◐ scanning…") + "\n"
	} else if m.planning {
		taskStatus += statusWarn.Render(" ◐ planning…") + "\n"
	} else if m.running {
		taskStatus += statusWarn.Render(" ◐ running…") + "\n"
	} else if m.chatStreaming {
		taskStatus += statusWarn.Render(" ◐ thinking…") + "\n"
	} else {
		taskStatus += statusOK.Render(" ● idle") + "\n"
	}
	sections = append(sections, taskStatus)

	content := strings.Join(sections, "\n")
	return sidebarStyle.Width(w).Height(h).Render(content)
}

func (m Model) renderTabs(w int) string {
	var tabs []string
	for v := viewID(0); v < viewCount; v++ {
		name := viewNames[v]
		key := viewKeys[v]
		label := fmt.Sprintf(" %s(%s) ", name, key)
		if v == m.currentView {
			tabs = append(tabs, tabActiveStyle.Render(label))
		} else {
			tabs = append(tabs, tabInactiveStyle.Render(label))
		}
	}
	return " " + strings.Join(tabs, dimStyle.Render("│"))
}
