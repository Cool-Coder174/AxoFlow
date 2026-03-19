package tui

// InputMode determines how keyboard input is dispatched.
type InputMode int

const (
	// NavigationMode allows single-key global hotkeys.
	NavigationMode InputMode = iota
	// ChatInputMode routes all text to the chat input; ESC returns to NavigationMode.
	ChatInputMode
	// WorkspacePickerMode captures text for the add-workspace flow.
	WorkspacePickerMode
	// PlanGoalMode captures text for plan goal entry.
	PlanGoalMode
)

var modeLabels = map[InputMode]string{
	NavigationMode:      "NAV",
	ChatInputMode:       "CHAT",
	WorkspacePickerMode: "WORKSPACE",
	PlanGoalMode:        "PLAN",
}

func (m InputMode) String() string {
	if label, ok := modeLabels[m]; ok {
		return label
	}
	return "???"
}

func (m InputMode) IsTextEntry() bool {
	return m == ChatInputMode || m == WorkspacePickerMode || m == PlanGoalMode
}
