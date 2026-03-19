package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/llm"
	"github.com/axoflow/axoflow/internal/models"
)

// ChatMessage represents a single message in the chat transcript.
type ChatMessage struct {
	Role      string
	Content   string
	Timestamp time.Time
	Action    *Action // non-nil if this message triggered an app action
}

// Engine manages chat state and orchestrates LLM communication.
type Engine struct {
	Messages   []ChatMessage
	Router     *Router
	llmReg     *llm.Registry
	systemCtx  string
}

// New creates a chat engine wired to the given LLM registry.
func New(reg *llm.Registry) *Engine {
	return &Engine{
		Router: NewRouter(),
		llmReg: reg,
	}
}

// SetContext updates the system prompt with workspace/repo context.
func (e *Engine) SetContext(profile *models.RepoProfile, graph *models.ModuleGraph, memory *models.RepoMemory, workspacePath string) {
	var b strings.Builder
	b.WriteString("You are AxoFlow, a coding agent orchestration assistant running inside a terminal TUI.\n")
	b.WriteString("You help users understand their codebase, plan changes, run adapters, and manage workspaces.\n\n")

	if workspacePath != "" {
		b.WriteString(fmt.Sprintf("Active workspace: %s\n", workspacePath))
	}

	if profile != nil {
		b.WriteString(fmt.Sprintf("Project: %s\n", profile.Name))
		if len(profile.Languages) > 0 {
			b.WriteString(fmt.Sprintf("Languages: %s\n", strings.Join(profile.Languages, ", ")))
		}
		if len(profile.Frameworks) > 0 {
			b.WriteString(fmt.Sprintf("Frameworks: %s\n", strings.Join(profile.Frameworks, ", ")))
		}
		if profile.IsMonorepo {
			b.WriteString("This is a monorepo.\n")
		}
	}

	if graph != nil && len(graph.Modules) > 0 {
		b.WriteString(fmt.Sprintf("\nModules (%d):\n", len(graph.Modules)))
		limit := 15
		if len(graph.Modules) < limit {
			limit = len(graph.Modules)
		}
		for _, m := range graph.Modules[:limit] {
			b.WriteString(fmt.Sprintf("  - %s (%s) [%s]\n", m.Name, m.Ecosystem, m.Role))
		}
	}

	if memory != nil && memory.ArchitectureSummary != "" {
		b.WriteString("\nArchitecture Summary:\n")
		b.WriteString(memory.ArchitectureSummary)
		b.WriteString("\n")
	}

	b.WriteString("\nYou can trigger app actions. When the user asks to scan, plan, switch workspace, etc., ")
	b.WriteString("explain what you're doing and provide helpful context about the results.\n")
	b.WriteString("Be concise but informative. Use terminal-friendly formatting.\n")

	e.systemCtx = b.String()
}

// AddWelcome adds an initial assistant message.
func (e *Engine) AddWelcome(workspacePath string) {
	content := "Welcome to AxoFlow. I'm your coding orchestration assistant.\n\n"
	if workspacePath != "" {
		content += fmt.Sprintf("Workspace: %s\n", workspacePath)
	}
	content += "Ask me to scan, plan, explain architecture, or manage your workspace.\n"
	content += "Press / to start typing, or use hotkeys in navigation mode."
	e.Messages = append(e.Messages, ChatMessage{
		Role: "assistant", Content: content, Timestamp: time.Now(),
	})
}

// ProcessMessage handles a user message, routing to commands or LLM.
// Returns the action to execute (if any) and whether an LLM call should be made.
func (e *Engine) ProcessMessage(ctx context.Context, userMsg string) (*ChatMessage, *Action, bool) {
	msg := ChatMessage{Role: "user", Content: userMsg, Timestamp: time.Now()}
	e.Messages = append(e.Messages, msg)

	action := e.Router.Route(userMsg)
	if action != nil {
		return &msg, action, false
	}

	provider, model := e.llmReg.Active()
	if provider == nil {
		resp := ChatMessage{
			Role:      "assistant",
			Content:   "No LLM provider is configured. You can still use commands like: scan, plan, show modules, switch workspace.\nConfigure a provider in settings or set an API key environment variable.",
			Timestamp: time.Now(),
		}
		e.Messages = append(e.Messages, resp)
		return &msg, nil, false
	}

	_ = model
	return &msg, nil, true
}

// BuildLLMRequest creates a ChatRequest from the current conversation history.
func (e *Engine) BuildLLMRequest() llm.ChatRequest {
	var msgs []llm.Message
	for _, m := range e.Messages {
		if m.Role == "user" || m.Role == "assistant" {
			msgs = append(msgs, llm.Message{Role: m.Role, Content: m.Content})
		}
	}
	_, model := e.llmReg.Active()
	return llm.ChatRequest{
		Model:    model,
		Messages: msgs,
		System:   e.systemCtx,
	}
}

// AddAssistantMessage appends a completed assistant response.
func (e *Engine) AddAssistantMessage(content string) {
	e.Messages = append(e.Messages, ChatMessage{
		Role: "assistant", Content: content, Timestamp: time.Now(),
	})
}

// AddSystemNotice appends an internal notice (e.g., scan complete).
func (e *Engine) AddSystemNotice(content string) {
	e.Messages = append(e.Messages, ChatMessage{
		Role: "system", Content: content, Timestamp: time.Now(),
	})
}

// MessageCount returns the number of messages.
func (e *Engine) MessageCount() int {
	return len(e.Messages)
}
