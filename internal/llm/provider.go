package llm

import (
	"context"
	"fmt"
	"os"
	"sync"
)

// Provider abstracts an LLM backend (local or cloud).
type Provider interface {
	Name() string
	DisplayName() string
	Available() bool
	Models() []string
	DefaultModel() string
	Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
	Stream(ctx context.Context, req ChatRequest) (<-chan StreamChunk, error)
}

type ChatRequest struct {
	Model     string
	Messages  []Message
	System    string
	MaxTokens int
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatResponse struct {
	Content string
	Model   string
	Usage   Usage
}

type StreamChunk struct {
	Content string
	Done    bool
	Error   error
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
}

// ProviderConfig holds configuration for an LLM provider.
type ProviderConfig struct {
	Type     string `json:"type"`
	Model    string `json:"model"`
	Endpoint string `json:"endpoint,omitempty"`
	APIKeyEnv string `json:"api_key_env,omitempty"`
}

// Registry manages available LLM providers.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
	order     []string
	active    string
	model     string
}

func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
	}
}

func (r *Registry) Register(p Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.Name()] = p
	r.order = append(r.order, p.Name())
}

func (r *Registry) Get(name string) (Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("llm provider not found: %s", name)
	}
	return p, nil
}

func (r *Registry) All() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Provider, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.providers[name])
	}
	return out
}

func (r *Registry) Available() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Provider
	for _, name := range r.order {
		if r.providers[name].Available() {
			out = append(out, r.providers[name])
		}
	}
	return out
}

func (r *Registry) SetActive(name, model string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.providers[name]; !ok {
		return fmt.Errorf("provider %s not registered", name)
	}
	r.active = name
	r.model = model
	return nil
}

func (r *Registry) Active() (Provider, string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.active == "" {
		return nil, ""
	}
	p := r.providers[r.active]
	model := r.model
	if model == "" && p != nil {
		model = p.DefaultModel()
	}
	return p, model
}

func (r *Registry) ActiveName() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active
}

func (r *Registry) ActiveModel() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.model != "" {
		return r.model
	}
	if r.active != "" {
		if p, ok := r.providers[r.active]; ok {
			return p.DefaultModel()
		}
	}
	return ""
}

// DefaultRegistry creates a registry with all supported providers pre-registered.
func DefaultRegistry(cfg ProviderConfig) *Registry {
	reg := NewRegistry()
	reg.Register(NewOllamaProvider(cfg.Endpoint))
	reg.Register(NewAnthropicProvider(""))
	reg.Register(NewOpenAIProvider(""))
	reg.Register(NewGeminiProvider(""))
	reg.Register(NewGrokProvider(""))

	if cfg.Type != "" {
		model := cfg.Model
		_ = reg.SetActive(cfg.Type, model)
	} else {
		for _, p := range reg.All() {
			if p.Available() {
				_ = reg.SetActive(p.Name(), p.DefaultModel())
				break
			}
		}
	}
	return reg
}

// LookupAPIKey reads an API key from environment variables.
func LookupAPIKey(envNames ...string) string {
	for _, name := range envNames {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}
