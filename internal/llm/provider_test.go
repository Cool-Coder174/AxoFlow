package llm

import (
	"testing"
)

func TestRegistryBasicOps(t *testing.T) {
	reg := NewRegistry()
	if len(reg.All()) != 0 {
		t.Fatal("new registry should be empty")
	}

	p := NewOllamaProvider("http://localhost:99999")
	reg.Register(p)

	if len(reg.All()) != 1 {
		t.Fatal("expected 1 provider")
	}

	got, err := reg.Get("ollama")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name() != "ollama" {
		t.Fatalf("expected ollama, got %s", got.Name())
	}

	_, err = reg.Get("nonexistent")
	if err == nil {
		t.Fatal("expected error for missing provider")
	}
}

func TestRegistrySetActive(t *testing.T) {
	reg := NewRegistry()
	reg.Register(NewOllamaProvider(""))
	reg.Register(NewAnthropicProvider(""))

	if err := reg.SetActive("ollama", "qwen2.5-coder:7b"); err != nil {
		t.Fatal(err)
	}

	p, model := reg.Active()
	if p == nil {
		t.Fatal("active provider should not be nil")
	}
	if p.Name() != "ollama" {
		t.Fatalf("expected ollama, got %s", p.Name())
	}
	if model != "qwen2.5-coder:7b" {
		t.Fatalf("expected qwen2.5-coder:7b, got %s", model)
	}

	if err := reg.SetActive("nonexistent", ""); err == nil {
		t.Fatal("expected error for nonexistent provider")
	}
}

func TestDefaultRegistry(t *testing.T) {
	reg := DefaultRegistry(ProviderConfig{})
	all := reg.All()
	if len(all) < 5 {
		t.Fatalf("expected at least 5 providers, got %d", len(all))
	}

	names := make(map[string]bool)
	for _, p := range all {
		names[p.Name()] = true
	}
	for _, expected := range []string{"ollama", "anthropic", "openai", "gemini", "grok"} {
		if !names[expected] {
			t.Errorf("missing provider: %s", expected)
		}
	}
}

func TestOllamaProviderUnavailable(t *testing.T) {
	p := NewOllamaProvider("http://localhost:99999")
	if p.Available() {
		t.Skip("ollama unexpectedly available on port 99999")
	}
	if p.Name() != "ollama" {
		t.Fatalf("expected ollama, got %s", p.Name())
	}
	if p.DisplayName() != "Ollama (Local)" {
		t.Fatalf("unexpected display name: %s", p.DisplayName())
	}
}

func TestAnthropicWithoutKey(t *testing.T) {
	p := NewAnthropicProvider("")
	if p.Available() {
		t.Skip("ANTHROPIC_API_KEY is set")
	}
	if p.Name() != "anthropic" {
		t.Fatalf("expected anthropic, got %s", p.Name())
	}
	if len(p.Models()) == 0 {
		t.Fatal("should return model list even without key")
	}
}

func TestOpenAIWithoutKey(t *testing.T) {
	p := NewOpenAIProvider("")
	if p.Available() {
		t.Skip("OPENAI_API_KEY is set")
	}
	if p.Name() != "openai" {
		t.Fatalf("expected openai, got %s", p.Name())
	}
}

func TestGrokWithoutKey(t *testing.T) {
	p := NewGrokProvider("")
	if p.Available() {
		t.Skip("GROK_API_KEY is set")
	}
	if p.Name() != "grok" {
		t.Fatalf("expected grok, got %s", p.Name())
	}
	if p.DisplayName() != "Grok / xAI" {
		t.Fatalf("unexpected display name: %s", p.DisplayName())
	}
}

func TestGeminiWithoutKey(t *testing.T) {
	p := NewGeminiProvider("")
	if p.Available() {
		t.Skip("GEMINI_API_KEY is set")
	}
	if p.Name() != "gemini" {
		t.Fatalf("expected gemini, got %s", p.Name())
	}
}
