package adapters

import (
	"testing"
)

func TestDefaultRegistryHasAdapters(t *testing.T) {
	reg := DefaultRegistry()
	all := reg.All()
	if len(all) != 3 {
		t.Errorf("expected 3 adapters, got %d", len(all))
	}

	names := reg.Names()
	expected := []string{"cursor-cli", "claude-code", "opencode"}
	for i, name := range expected {
		if names[i] != name {
			t.Errorf("expected adapter %d to be %s, got %s", i, name, names[i])
		}
	}
}

func TestRegistryGet(t *testing.T) {
	reg := DefaultRegistry()

	a, err := reg.Get("cursor-cli")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.Name() != "cursor-cli" {
		t.Errorf("expected cursor-cli, got %s", a.Name())
	}

	_, err = reg.Get("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent adapter")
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
