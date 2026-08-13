package adapters

import (
	"testing"
)

func TestDefaultRegistryHasCursorAgent(t *testing.T) {
	reg := DefaultRegistry()
	all := reg.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 adapter in MVP registry, got %d: %v", len(all), reg.Names())
	}
	if all[0].Name() != "cursor-agent" {
		t.Errorf("expected cursor-agent, got %s", all[0].Name())
	}
}

func TestRegistryGet(t *testing.T) {
	reg := DefaultRegistry()

	a, err := reg.Get("cursor-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.Name() != "cursor-agent" {
		t.Errorf("expected cursor-agent, got %s", a.Name())
	}

	_, err = reg.Get("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent adapter")
	}
}

// TestObsoleteAdaptersRemoved ensures no MVP path can accidentally
// resolve the retired cursor-cli/claude-code/opencode adapters.
func TestObsoleteAdaptersRemoved(t *testing.T) {
	reg := DefaultRegistry()
	for _, name := range []string{"cursor-cli", "claude-code", "opencode"} {
		if _, err := reg.Get(name); err == nil {
			t.Errorf("adapter %s should not be registered in MVP registry", name)
		}
	}
}

func TestAdapterCapabilities(t *testing.T) {
	reg := DefaultRegistry()

	for _, a := range reg.All() {
		caps := a.Capabilities()
		if len(caps) == 0 {
			t.Errorf("adapter %s has no capabilities", a.Name())
		}
	}
}
