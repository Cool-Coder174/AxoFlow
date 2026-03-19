package planner

import (
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

type Planner struct {
	Registry *adapters.Registry
}

func New(reg *adapters.Registry) *Planner {
	return &Planner{Registry: reg}
}

func (p *Planner) CreatePlan(goal string, profile models.RepoProfile, policyReq bool) models.Plan {
	now := time.Now()
	plan := models.Plan{
		ID:            uuid.New().String(),
		Goal:          goal,
		RepoPath:      profile.Path,
		RepoSummary:   buildSummary(profile),
		NeedsApproval: policyReq,
		Status:        models.PlanStatusDraft,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	plan.Steps = p.generateSteps(goal, profile)
	plan.Adapter = p.recommendAdapter(profile)
	plan.RiskNotes = p.assessRisks(goal, profile)

	return plan
}

func (p *Planner) generateSteps(goal string, profile models.RepoProfile) []models.PlanStep {
	goalLower := strings.ToLower(goal)
	var steps []models.PlanStep
	order := 1

	addStep := func(title, desc string) {
		steps = append(steps, models.PlanStep{
			ID:          uuid.New().String(),
			Order:       order,
			Title:       title,
			Description: desc,
			Status:      models.StepStatusPending,
		})
		order++
	}

	addStep("Analyze workspace", fmt.Sprintf("Review the %s codebase structure and understand current state", profile.Name))

	if containsAny(goalLower, "add", "create", "implement", "build", "new") {
		addStep("Plan implementation", "Identify files to create or modify and design the approach")
		addStep("Implement changes", "Write the code changes following project conventions")
	}

	if containsAny(goalLower, "fix", "bug", "error", "issue", "debug") {
		addStep("Locate issue", "Find the root cause of the problem in the codebase")
		addStep("Implement fix", "Apply the minimal correct fix")
	}

	if containsAny(goalLower, "refactor", "clean", "improve", "optimize") {
		addStep("Identify targets", "Find code that needs refactoring")
		addStep("Apply refactoring", "Restructure code while preserving behavior")
	}

	if containsAny(goalLower, "test") {
		addStep("Write tests", "Create or update test cases")
	}

	if profile.TestCmd != "" {
		addStep("Run tests", fmt.Sprintf("Execute: %s", profile.TestCmd))
	}

	if profile.LintCmd != "" {
		addStep("Check lint", fmt.Sprintf("Execute: %s", profile.LintCmd))
	}

	addStep("Verify changes", "Review all modifications for correctness and completeness")

	return steps
}

func (p *Planner) recommendAdapter(profile models.RepoProfile) string {
	available := p.Registry.Available()
	if len(available) > 0 {
		return available[0].Name()
	}
	all := p.Registry.All()
	if len(all) > 0 {
		return all[0].Name()
	}
	return "cursor-cli"
}

func (p *Planner) assessRisks(goal string, profile models.RepoProfile) []string {
	var risks []string
	goalLower := strings.ToLower(goal)

	if containsAny(goalLower, "delete", "remove", "drop", "destroy") {
		risks = append(risks, "Goal involves destructive operations — review carefully")
	}

	if containsAny(goalLower, "database", "migration", "schema") {
		risks = append(risks, "Database changes detected — ensure backups exist")
	}

	if containsAny(goalLower, "deploy", "production", "release") {
		risks = append(risks, "Production-facing changes — extra review recommended")
	}

	if !profile.IsGit {
		risks = append(risks, "No git repository detected — changes cannot be easily reverted")
	}

	if profile.TestCmd == "" {
		risks = append(risks, "No test command detected — manual verification recommended")
	}

	return risks
}

func buildSummary(profile models.RepoProfile) string {
	parts := []string{profile.Name}
	if len(profile.Languages) > 0 {
		parts = append(parts, strings.Join(profile.Languages, "/"))
	}
	if len(profile.Frameworks) > 0 {
		parts = append(parts, strings.Join(profile.Frameworks, "+"))
	}
	if profile.PackageManager != "" {
		parts = append(parts, profile.PackageManager)
	}
	return strings.Join(parts, " · ")
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func FormatPlan(plan models.Plan) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("  Plan: %s\n", plan.ID[:8]))
	b.WriteString(fmt.Sprintf("  Goal: %s\n", plan.Goal))
	b.WriteString(fmt.Sprintf("  Repo: %s\n", plan.RepoSummary))
	b.WriteString(fmt.Sprintf("  Adapter: %s\n", plan.Adapter))
	b.WriteString(fmt.Sprintf("  Status: %s\n", plan.Status))
	if plan.NeedsApproval {
		b.WriteString("  Approval: required\n")
	}
	b.WriteString(fmt.Sprintf("\n  Steps (%d):\n", len(plan.Steps)))
	for _, step := range plan.Steps {
		marker := "○"
		switch step.Status {
		case models.StepStatusDone:
			marker = "●"
		case models.StepStatusRunning:
			marker = "◐"
		case models.StepStatusFailed:
			marker = "✕"
		case models.StepStatusSkipped:
			marker = "—"
		}
		b.WriteString(fmt.Sprintf("    %s %d. %s\n", marker, step.Order, step.Title))
		if step.Description != "" {
			b.WriteString(fmt.Sprintf("         %s\n", step.Description))
		}
	}

	if len(plan.RiskNotes) > 0 {
		b.WriteString("\n  Risks:\n")
		for _, r := range plan.RiskNotes {
			b.WriteString(fmt.Sprintf("    ⚠ %s\n", r))
		}
	}

	return b.String()
}
