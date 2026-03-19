package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/axoflow/axoflow/internal/planner"
)

// renderSettingsView renders the configuration/settings panel.
func (m Model) renderSettingsView(w int) string {
	style := panelStyle.Width(w - 2)
	var c strings.Builder
	c.WriteString(labelStyle.Render("⟡ Settings") + "\n\n")

	// LLM Provider
	c.WriteString(sectionTitle.Render("  LLM Provider") + "\n")
	for _, p := range m.app.LLMRegistry.All() {
		icon := statusErr.Render("○")
		status := "no key"
		if p.Available() {
			icon = statusOK.Render("●")
			status = "ready"
		}
		activeTag := ""
		if p.Name() == m.app.LLMRegistry.ActiveName() {
			activeTag = selectedStyle.Render(" ◀ active")
		}
		c.WriteString(fmt.Sprintf("    %s %s  %s%s\n",
			icon, valueStyle.Render(p.DisplayName()), dimStyle.Render(status), activeTag))
	}
	c.WriteString("\n")

	c.WriteString(dimStyle.Render("    Chat commands: 'use ollama', 'use anthropic', 'use openai'…") + "\n\n")

	// Active Model
	c.WriteString(sectionTitle.Render("  Active Model") + "\n")
	if p, mdl := m.app.LLMRegistry.Active(); p != nil {
		c.WriteString(fmt.Sprintf("    %s / %s\n", valueStyle.Render(p.DisplayName()), tagStyle.Render(mdl)))
		c.WriteString(dimStyle.Render("    Available: "+strings.Join(p.Models(), ", ")) + "\n")
	} else {
		c.WriteString(dimStyle.Render("    No provider selected") + "\n")
	}
	c.WriteString("\n")

	// Planner Strategy
	c.WriteString(sectionTitle.Render("  Planner Strategy") + "\n")
	strategy := m.app.Config.PlannerStrategy
	if strategy == "" {
		strategy = string(planner.StrategyDeterministic)
	}
	strategies := []struct{ name, desc string }{
		{string(planner.StrategyDeterministic), "Rule-based planning, no LLM required"},
		{string(planner.StrategyLLMPreferred), "Use LLM when available, fall back to rules"},
		{string(planner.StrategyLLMOnly), "Always use LLM (fails without provider)"},
	}
	for _, s := range strategies {
		marker := dimStyle.Render("○")
		if s.name == strategy {
			marker = selectedStyle.Render("●")
		}
		c.WriteString(fmt.Sprintf("    %s %s  %s\n",
			marker, valueStyle.Render(s.name), dimStyle.Render(s.desc)))
	}
	c.WriteString("\n")

	// Stemmer
	c.WriteString(sectionTitle.Render("  Stemmer") + "\n")
	stemmerType := m.app.Config.StemmerType
	if stemmerType == "" {
		stemmerType = "simple"
	}
	stemmers := []struct{ name, desc string }{
		{"simple", "Lightweight suffix stripper (fast, approximate)"},
		{"porter", "Porter stemming algorithm (more accurate English)"},
	}
	for _, s := range stemmers {
		marker := dimStyle.Render("○")
		if s.name == stemmerType {
			marker = selectedStyle.Render("●")
		}
		c.WriteString(fmt.Sprintf("    %s %s  %s\n",
			marker, valueStyle.Render(s.name), dimStyle.Render(s.desc)))
	}
	c.WriteString("\n")

	// Parser Backends
	c.WriteString(sectionTitle.Render("  Parser Backends") + "\n")
	c.WriteString(dimStyle.Render("    All languages: native (CGO-free)") + "\n")
	c.WriteString(dimStyle.Render("    tree-sitter: available as optional extension") + "\n")
	c.WriteString(dimStyle.Render("    Build with -tags treesitter for tree-sitter support") + "\n\n")

	// Workspaces
	c.WriteString(sectionTitle.Render("  Workspaces") + "\n")
	if m.app.WorkspaceMgr.Count() == 0 {
		c.WriteString(dimStyle.Render("    (none) — press 'a' to add") + "\n")
	} else {
		for i, ws := range m.app.WorkspaceMgr.Workspaces {
			marker := dimStyle.Render("○")
			if i == m.app.WorkspaceMgr.ActiveIdx {
				marker = selectedStyle.Render("●")
			}
			c.WriteString(fmt.Sprintf("    %s %s\n      %s\n",
				marker, valueStyle.Render(ws.Name), dimStyle.Render(ws.Path)))
		}
	}
	c.WriteString("\n")

	// Environment Variables
	c.WriteString(sectionTitle.Render("  Environment Variables") + "\n")
	envVars := []struct{ name, desc string }{
		{"ANTHROPIC_API_KEY", "Anthropic Claude"},
		{"OPENAI_API_KEY", "OpenAI"},
		{"GEMINI_API_KEY", "Google Gemini"},
		{"GROK_API_KEY", "Grok / xAI"},
	}
	for _, ev := range envVars {
		icon := statusErr.Render("○")
		if lookupEnvSet(ev.name) {
			icon = statusOK.Render("●")
		}
		c.WriteString(fmt.Sprintf("    %s %s  %s\n",
			icon, dimStyle.Render(ev.name), dimStyle.Render(ev.desc)))
	}
	c.WriteString(dimStyle.Render("    Ollama: auto-detected at localhost:11434") + "\n")

	return style.Render(c.String())
}

func lookupEnvSet(name string) bool {
	return os.Getenv(name) != ""
}
