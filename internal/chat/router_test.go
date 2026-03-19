package chat

import (
	"testing"
)

func TestRouterDirectCommands(t *testing.T) {
	r := NewRouter()

	tests := []struct {
		input    string
		wantKind ActionKind
		wantNil  bool
	}{
		{"scan", ActionScan, false},
		{"help", ActionShowHelp, false},
		{"scan this workspace", ActionScan, false},
		{"show modules", ActionShowModules, false},
		{"show overview", ActionShowOverview, false},
		{"show memory", ActionShowMemory, false},
		{"display architecture", ActionShowArchitecture, false},
		{"show adapters", ActionShowAdapters, false},
		{"show relationships", ActionShowRelations, false},
		{"use ollama", ActionSetProvider, false},
		{"switch to anthropic", ActionSetProvider, false},
		{"use local", ActionSetProvider, false},
		{"plan add authentication to the app", ActionPlan, false},
		{"run current plan", ActionRun, false},
		{"switch workspace /home/user/project", ActionSwitchWorkspace, false},
		{"add workspace /tmp/new", ActionAddWorkspace, false},
		{"what is the meaning of life", ActionKind(""), true},
		{"explain how the router works", ActionKind(""), true},
		{"", ActionKind(""), true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			action := r.Route(tt.input)
			if tt.wantNil {
				if action != nil {
					t.Errorf("expected nil action for %q, got %s", tt.input, action.Kind)
				}
				return
			}
			if action == nil {
				t.Fatalf("expected action %s for %q, got nil", tt.wantKind, tt.input)
			}
			if action.Kind != tt.wantKind {
				t.Errorf("for %q: expected %s, got %s", tt.input, tt.wantKind, action.Kind)
			}
		})
	}
}

func TestRouterProviderExtraction(t *testing.T) {
	r := NewRouter()

	tests := []struct {
		input        string
		wantProvider string
	}{
		{"use ollama", "ollama"},
		{"switch to anthropic", "anthropic"},
		{"use claude", "anthropic"},
		{"use local", "ollama"},
		{"set provider openai", "openai"},
		{"use gemini", "gemini"},
		{"switch provider grok", "grok"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			action := r.Route(tt.input)
			if action == nil {
				t.Fatalf("expected action for %q", tt.input)
			}
			if action.Payload == nil {
				t.Fatalf("expected payload for %q", tt.input)
			}
			if got := action.Payload["provider"]; got != tt.wantProvider {
				t.Errorf("for %q: expected provider %s, got %s", tt.input, tt.wantProvider, got)
			}
		})
	}
}

func TestRouterPlanGoalExtraction(t *testing.T) {
	r := NewRouter()

	action := r.Route("plan add dark mode to the settings page")
	if action == nil {
		t.Fatal("expected plan action")
	}
	if action.Kind != ActionPlan {
		t.Fatalf("expected plan, got %s", action.Kind)
	}
	if action.Payload == nil || action.Payload["goal"] == "" {
		t.Fatal("expected goal in payload")
	}
}
