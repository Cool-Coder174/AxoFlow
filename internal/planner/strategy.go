package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/llm"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

// Strategy selects which planner implementation to use.
type Strategy string

const (
	StrategyDeterministic Strategy = "deterministic"
	StrategyLLMPreferred  Strategy = "llm_preferred"
	StrategyLLMOnly       Strategy = "llm_only"
)

// StrategySelector picks the best planner based on configuration and availability.
type StrategySelector struct {
	strategy    Strategy
	deterministic *Planner
	llmProvider *LLMPlannerProvider
}

// NewStrategySelector creates a selector with fallback behavior.
func NewStrategySelector(strategy Strategy, planner *Planner, llmReg *llm.Registry) *StrategySelector {
	ss := &StrategySelector{
		strategy:      strategy,
		deterministic: planner,
	}
	if llmReg != nil {
		ss.llmProvider = &LLMPlannerProvider{registry: llmReg}
	}
	return ss
}

// CreatePlan produces a plan using the configured strategy.
func (ss *StrategySelector) CreatePlan(ctx context.Context, input PlanInput) models.Plan {
	switch ss.strategy {
	case StrategyLLMOnly:
		if ss.llmProvider != nil {
			if plan, err := ss.llmProvider.CreatePlan(ctx, input); err == nil {
				return plan
			}
		}
		return ss.deterministic.CreatePlanWithContext(input)

	case StrategyLLMPreferred:
		if ss.llmProvider != nil {
			if plan, err := ss.llmProvider.CreatePlan(ctx, input); err == nil {
				return plan
			}
		}
		return ss.deterministic.CreatePlanWithContext(input)

	default: // StrategyDeterministic
		return ss.deterministic.CreatePlanWithContext(input)
	}
}

// LLMPlannerProvider creates plans using an LLM for richer goal analysis.
type LLMPlannerProvider struct {
	registry *llm.Registry
}

// CreatePlan uses an LLM to generate a structured plan from the goal and repo context.
func (lp *LLMPlannerProvider) CreatePlan(ctx context.Context, input PlanInput) (models.Plan, error) {
	provider, model := lp.registry.Active()
	if provider == nil {
		return models.Plan{}, fmt.Errorf("no active LLM provider")
	}

	systemPrompt := buildPlannerSystemPrompt(input)
	userPrompt := buildPlannerUserPrompt(input)

	resp, err := provider.Chat(ctx, llm.ChatRequest{
		Model:     model,
		Messages:  []llm.Message{{Role: "user", Content: userPrompt}},
		System:    systemPrompt,
		MaxTokens: 2048,
	})
	if err != nil {
		return models.Plan{}, fmt.Errorf("llm planner: %w", err)
	}

	plan := parseLLMPlanResponse(resp.Content, input)
	return plan, nil
}

func buildPlannerSystemPrompt(input PlanInput) string {
	var b strings.Builder
	b.WriteString("You are a code planning assistant. Generate a structured plan for the given goal.\n")
	b.WriteString("Output valid JSON with this structure:\n")
	b.WriteString(`{"steps": [{"title": "...", "description": "..."}], "risk_notes": ["..."], "target_modules": ["..."]}`)
	b.WriteString("\n\nContext about the repository:\n")

	b.WriteString(fmt.Sprintf("Name: %s\n", input.Profile.Name))
	if len(input.Profile.Languages) > 0 {
		b.WriteString(fmt.Sprintf("Languages: %s\n", strings.Join(input.Profile.Languages, ", ")))
	}

	if input.Graph != nil {
		b.WriteString(fmt.Sprintf("Modules: %d\n", len(input.Graph.Modules)))
		for _, m := range input.Graph.Modules {
			b.WriteString(fmt.Sprintf("  - %s (%s, %s)\n", m.Name, m.Ecosystem, m.Role))
		}
	}

	if input.Memory != nil && input.Memory.ArchitectureSummary != "" {
		b.WriteString("\nArchitecture:\n")
		b.WriteString(input.Memory.ArchitectureSummary)
	}

	return b.String()
}

func buildPlannerUserPrompt(input PlanInput) string {
	return fmt.Sprintf("Create a plan for: %s", input.Goal)
}

type llmPlanJSON struct {
	Steps         []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"steps"`
	RiskNotes     []string `json:"risk_notes"`
	TargetModules []string `json:"target_modules"`
}

func parseLLMPlanResponse(content string, input PlanInput) models.Plan {
	now := time.Now()
	plan := models.Plan{
		ID:        uuid.New().String(),
		Goal:      input.Goal,
		RepoPath:  input.Profile.Path,
		Status:    models.PlanStatusDraft,
		CreatedAt: now,
		UpdatedAt: now,
	}

	// Try to extract JSON from the response
	jsonStr := extractJSON(content)
	var parsed llmPlanJSON
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err == nil {
		for i, s := range parsed.Steps {
			plan.Steps = append(plan.Steps, models.PlanStep{
				ID:          uuid.New().String(),
				Order:       i + 1,
				Title:       s.Title,
				Description: s.Description,
				Status:      models.StepStatusPending,
			})
		}
		plan.RiskNotes = parsed.RiskNotes
		plan.TargetModules = parsed.TargetModules
	}

	// Fallback: if no steps parsed, create a single step with the LLM content
	if len(plan.Steps) == 0 {
		plan.Steps = []models.PlanStep{{
			ID:          uuid.New().String(),
			Order:       1,
			Title:       "Execute goal",
			Description: content,
			Status:      models.StepStatusPending,
		}}
	}

	return plan
}

func extractJSON(s string) string {
	// Find the first { and last } to extract JSON
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}
