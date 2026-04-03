package tui

import "github.com/charmbracelet/lipgloss"

var (
	cyan    = lipgloss.Color("#00D4AA")
	dim     = lipgloss.Color("#6C6F85")
	white   = lipgloss.Color("#CDD6F4")
	darkBg  = lipgloss.Color("#1E1E2E")
	panelBg = lipgloss.Color("#181825")
	accent  = lipgloss.Color("#F5C2E7")
	green   = lipgloss.Color("#A6E3A1")
	yellow  = lipgloss.Color("#F9E2AF")
	red     = lipgloss.Color("#F38BA8")
	blue    = lipgloss.Color("#89B4FA")
	teal    = lipgloss.Color("#94E2D5")
	surface = lipgloss.Color("#313244")
	overlay = lipgloss.Color("#45475A")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyan).
			Background(darkBg).
			PaddingLeft(1).
			PaddingRight(1)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(overlay).
			Background(panelBg).
			Padding(0, 1)

	labelStyle = lipgloss.NewStyle().
			Foreground(accent).
			Bold(true)

	valueStyle = lipgloss.NewStyle().
			Foreground(white)

	dimStyle = lipgloss.NewStyle().
			Foreground(dim)

	statusOK = lipgloss.NewStyle().
			Foreground(green)

	statusWarn = lipgloss.NewStyle().
			Foreground(yellow)

	statusErr = lipgloss.NewStyle().
			Foreground(red)

	keyStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true)

	helpStyle = lipgloss.NewStyle().
			Foreground(dim)

	footerStyle = lipgloss.NewStyle().
			Foreground(dim).
			Background(darkBg).
			PaddingLeft(1)

	tabActiveStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true).
			Underline(true)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(dim)

	selectedStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true)

	sectionTitle = lipgloss.NewStyle().
			Foreground(teal).
			Bold(true)

	tagStyle = lipgloss.NewStyle().
			Foreground(blue)

	// Top bar with app title, provider, workspace, mode
	topBarStyle = lipgloss.NewStyle().
			Background(darkBg).
			Foreground(white).
			PaddingLeft(0)

	// Mode badge in top bar
	modeBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(darkBg).
			Background(cyan)

	// Sidebar styling
	sidebarStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(overlay).
			Background(panelBg).
			Padding(0, 0)

	// Chat panel (center)
	chatPanelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(overlay).
			Background(panelBg)

	// Active chat panel gets highlighted border
	chatPanelActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(cyan).
				Background(panelBg)

	// Chat message styles
	userMsgStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(darkBg).
			Background(cyan).
			PaddingLeft(1).
			PaddingRight(1)

	assistantMsgStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(darkBg).
				Background(accent).
				PaddingLeft(1).
				PaddingRight(1)

	systemMsgStyle = lipgloss.NewStyle().
			Foreground(dim).
			Italic(true)

	streamIndicator = lipgloss.NewStyle().
			Foreground(yellow).
			Bold(true)

	// Chat input styles
	chatInputActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.NormalBorder(), true, false, false, false).
				BorderForeground(cyan).
				Foreground(white).
				PaddingLeft(1)

	chatInputIdleStyle = lipgloss.NewStyle().
				Border(lipgloss.NormalBorder(), true, false, false, false).
				BorderForeground(overlay).
				Foreground(dim).
				PaddingLeft(1)

	chatCursorStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true)

	// Message header separator rule (─ chars between role label and timestamp)
	msgRuleStyle = lipgloss.NewStyle().
			Foreground(overlay)

	// Message timestamp displayed in header lines
	msgTimestampStyle = lipgloss.NewStyle().
				Foreground(dim)

	// Scroll hint shown at the top of the transcript when scrolled up
	scrollHintStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Italic(true)

	// Empty-state center style for the large heading
	emptyChatTitleStyle = lipgloss.NewStyle().
				Foreground(cyan).
				Bold(true)

	// Empty-state hint lines
	emptyChatHintStyle = lipgloss.NewStyle().
				Foreground(dim)
)
