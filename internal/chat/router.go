package chat

import (
	"strings"
)

// ActionKind identifies a structured app action triggered by chat.
type ActionKind string

const (
	ActionScan             ActionKind = "scan"
	ActionPlan             ActionKind = "plan"
	ActionRun              ActionKind = "run"
	ActionShowModules      ActionKind = "show_modules"
	ActionShowOverview     ActionKind = "show_overview"
	ActionShowMemory       ActionKind = "show_memory"
	ActionShowArchitecture ActionKind = "show_architecture"
	ActionSwitchWorkspace  ActionKind = "switch_workspace"
	ActionAddWorkspace     ActionKind = "add_workspace"
	ActionSetProvider      ActionKind = "set_provider"
	ActionRefreshGraph     ActionKind = "refresh_graph"
	ActionShowAdapters     ActionKind = "show_adapters"
	ActionShowHelp         ActionKind = "show_help"
	ActionShowRelations    ActionKind = "show_relations"
)

// Action represents a structured command the chat can trigger.
type Action struct {
	Kind    ActionKind
	Payload map[string]string
}

// Router matches user input to structured app actions.
type Router struct {
	patterns []routePattern
}

type routePattern struct {
	keywords [][]string // each sub-slice is an OR group; all groups must match
	kind     ActionKind
	extract  func(string) map[string]string
}

// NewRouter creates a command router with built-in patterns.
func NewRouter() *Router {
	r := &Router{}
	r.patterns = []routePattern{
		{keywords: [][]string{{"scan"}}, kind: ActionScan},
		{keywords: [][]string{{"refresh", "rebuild"}, {"graph", "module"}}, kind: ActionRefreshGraph},
		{keywords: [][]string{{"show", "list", "display"}, {"module", "package"}}, kind: ActionShowModules},
		{keywords: [][]string{{"show", "display"}, {"overview", "summary"}}, kind: ActionShowOverview},
		{keywords: [][]string{{"show", "display"}, {"memory", "notes"}}, kind: ActionShowMemory},
		{keywords: [][]string{{"show", "explain", "describe", "summarize", "display"}, {"architecture", "arch"}}, kind: ActionShowArchitecture},
		{keywords: [][]string{{"show", "list", "display"}, {"adapter", "provider"}}, kind: ActionShowAdapters},
		{keywords: [][]string{{"show", "display"}, {"relation", "relationship", "depend", "edge"}}, kind: ActionShowRelations},
		{keywords: [][]string{{"help"}}, kind: ActionShowHelp},
		{
			keywords: [][]string{{"switch", "change", "use"}, {"workspace", "project", "directory"}},
			kind:     ActionSwitchWorkspace,
			extract:  extractWorkspacePath,
		},
		{
			keywords: [][]string{{"add"}, {"workspace", "project", "directory", "path"}},
			kind:     ActionAddWorkspace,
			extract:  extractWorkspacePath,
		},
		{
			keywords: [][]string{{"use", "switch", "set"}, {"provider", "ollama", "anthropic", "openai", "gemini", "grok", "claude", "local"}},
			kind:     ActionSetProvider,
			extract:  extractProvider,
		},
		{keywords: [][]string{{"run", "execute"}, {"plan", "current"}}, kind: ActionRun},
		{
			keywords: [][]string{{"plan", "create plan", "hatch"}},
			kind:     ActionPlan,
			extract:  extractPlanGoal,
		},
	}
	return r
}

// Route attempts to match a user message to a structured action.
// Returns nil if no command pattern matches (message should go to LLM).
func (r *Router) Route(input string) *Action {
	lower := strings.ToLower(strings.TrimSpace(input))
	words := strings.Fields(lower)
	if len(words) == 0 {
		return nil
	}

	// Direct single-word commands
	switch words[0] {
	case "scan":
		return &Action{Kind: ActionScan}
	case "help":
		return &Action{Kind: ActionShowHelp}
	}

	// Pattern matching
	for _, p := range r.patterns {
		if matchPattern(lower, p.keywords) {
			action := &Action{Kind: p.kind}
			if p.extract != nil {
				action.Payload = p.extract(input)
			}
			return action
		}
	}

	return nil
}

func matchPattern(input string, groups [][]string) bool {
	for _, group := range groups {
		found := false
		for _, kw := range group {
			if strings.Contains(input, kw) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func extractWorkspacePath(input string) map[string]string {
	// Try to find a path-like token (contains / or \ or starts with ~ or .)
	words := strings.Fields(input)
	for _, w := range words {
		if strings.ContainsAny(w, "/\\") || strings.HasPrefix(w, "~") || strings.HasPrefix(w, ".") {
			return map[string]string{"path": w}
		}
	}
	// Take the last meaningful token as a workspace name
	if len(words) > 2 {
		return map[string]string{"path": words[len(words)-1]}
	}
	return nil
}

func extractProvider(input string) map[string]string {
	lower := strings.ToLower(input)
	providers := []string{"ollama", "anthropic", "openai", "gemini", "grok", "claude", "local"}
	for _, p := range providers {
		if strings.Contains(lower, p) {
			name := p
			if name == "claude" {
				name = "anthropic"
			}
			if name == "local" {
				name = "ollama"
			}
			return map[string]string{"provider": name}
		}
	}

	// Try to extract model name after "with" or "model"
	words := strings.Fields(lower)
	for i, w := range words {
		if (w == "with" || w == "model") && i+1 < len(words) {
			return map[string]string{"model": words[i+1]}
		}
	}
	return nil
}

func extractPlanGoal(input string) map[string]string {
	lower := strings.ToLower(input)
	// Strip the command prefix
	for _, prefix := range []string{"plan ", "create plan ", "hatch "} {
		if strings.HasPrefix(lower, prefix) {
			goal := strings.TrimSpace(input[len(prefix):])
			if goal != "" {
				return map[string]string{"goal": goal}
			}
		}
	}
	return map[string]string{"goal": input}
}
