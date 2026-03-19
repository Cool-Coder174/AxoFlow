package tui

import "github.com/charmbracelet/lipgloss"

var (
	purple  = lipgloss.Color("#9D4EDD")
	cyan    = lipgloss.Color("#00D4AA")
	pink    = lipgloss.Color("#FF6B9D")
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

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyan).
			Background(darkBg).
			PaddingLeft(1).
			PaddingRight(1)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(purple).
			MarginBottom(1)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#45475A")).
			Background(panelBg).
			Padding(0, 1)

	focusedPanelStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(cyan).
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
			MarginTop(1)

	tabActiveStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true).
			Underline(true)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(dim)

	selectedStyle = lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true)

	listItemStyle = lipgloss.NewStyle().
			Foreground(white)

	sectionTitle = lipgloss.NewStyle().
			Foreground(teal).
			Bold(true)

	tagStyle = lipgloss.NewStyle().
			Foreground(blue)
)
