package planner

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/google/uuid"
)

type PlannerProvider interface {
	CreatePlan(input PlanInput) models.Plan
}

type PlanInput struct {
	Goal          string
	Profile       models.RepoProfile
	Graph         *models.ModuleGraph
	Memory        *models.RepoMemory
	PolicyRequire bool
}

type Planner struct {
	Registry *adapters.Registry
}

func New(reg *adapters.Registry) *Planner {
	return &Planner{Registry: reg}
}

func (p *Planner) CreatePlan(goal string, profile models.RepoProfile, policyReq bool) models.Plan {
	return p.CreatePlanWithContext(PlanInput{
		Goal:          goal,
		Profile:       profile,
		PolicyRequire: policyReq,
	})
}

func (p *Planner) CreatePlanWithContext(input PlanInput) models.Plan {
	now := time.Now()
	plan := models.Plan{
		ID:            uuid.New().String(),
		Goal:          input.Goal,
		RepoPath:      input.Profile.Path,
		RepoSummary:   buildSummary(input.Profile),
		NeedsApproval: input.PolicyRequire,
		Status:        models.PlanStatusDraft,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	// Phase 1: Goal analysis
	goalType := classifyGoal(input.Goal)
	keywords := extractKeywords(input.Goal)

	// Phase 2: Memory retrieval
	var priorAdapters []string
	var priorTargets []string
	if input.Memory != nil {
		priorAdapters = input.Memory.PriorTargets
		for _, n := range input.Memory.Notes {
			if n.Kind == models.NoteRunResult {
				for _, tag := range n.Tags {
					if tag != "success" && tag != "failed" {
						priorAdapters = append(priorAdapters, tag)
					}
				}
			}
		}
		priorTargets = input.Memory.PriorTargets
	}

	// Phase 3: Package graph lookup + target selection
	var targetModules []models.ModuleNode
	if input.Graph != nil && len(input.Graph.Modules) > 0 {
		targetModules = graph.FindRelevantModules(*input.Graph, keywords, 5)
		for _, m := range targetModules {
			plan.TargetModules = append(plan.TargetModules, m.Name)
			// Populate concrete repo-relative paths. The workflow service
			// canonicalizes these and rejects any that escape the repo root.
			if m.Path != "" && m.Path != "." {
				plan.TargetPaths = append(plan.TargetPaths, m.Path)
			}
		}
	}

	// Phase 4: Step generation (using goal type, targets, profile)
	plan.Steps = p.generateSteps(input.Goal, goalType, input.Profile, targetModules, input.Memory)

	// Phase 5: Command/test suggestion
	p.enrichStepsWithCommands(&plan, input.Profile, targetModules)

	// Phase 6: Adapter recommendation
	plan.Adapter = p.recommendAdapter(input.Profile, goalType, priorAdapters)

	// Phase 7: Risk synthesis
	plan.RiskNotes = p.assessRisks(input.Goal, input.Profile, targetModules, priorTargets)

	_ = priorTargets

	// Stable ordering for reproducible plan digests. TargetModules and
	// TargetPaths are user-visible summaries — sorting them does not
	// change semantics but keeps the canonical serialization stable.
	sort.Strings(plan.TargetModules)
	sort.Strings(plan.TargetPaths)

	return plan
}

type goalType string

const (
	goalCreate   goalType = "create"
	goalFix      goalType = "fix"
	goalRefactor goalType = "refactor"
	goalTest     goalType = "test"
	goalDocs     goalType = "docs"
	goalDeploy   goalType = "deploy"
	goalGeneral  goalType = "general"
)

func classifyGoal(goal string) goalType {
	g := strings.ToLower(goal)
	switch {
	case containsAny(g, "add", "create", "implement", "build", "new", "feature"):
		return goalCreate
	case containsAny(g, "fix", "bug", "error", "issue", "debug", "patch"):
		return goalFix
	case containsAny(g, "refactor", "clean", "improve", "optimize", "restructure", "simplify"):
		return goalRefactor
	case containsAny(g, "test", "spec", "coverage"):
		return goalTest
	case containsAny(g, "doc", "readme", "comment", "document"):
		return goalDocs
	case containsAny(g, "deploy", "release", "publish", "ship"):
		return goalDeploy
	default:
		return goalGeneral
	}
}

func extractKeywords(goal string) []string {
	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true,
		"in": true, "to": true, "for": true, "of": true, "with": true,
		"is": true, "it": true, "on": true, "at": true, "by": true,
		"this": true, "that": true, "from": true, "as": true, "be": true,
		"add": true, "create": true, "fix": true, "implement": true,
		"build": true, "new": true, "should": true, "can": true,
		"need": true, "make": true, "update": true, "change": true,
	}
	words := strings.Fields(strings.ToLower(goal))
	var keywords []string
	for _, w := range words {
		w = strings.Trim(w, ".,!?\"'()[]{}:;")
		if len(w) > 2 && !stopWords[w] {
			keywords = append(keywords, w)
		}
	}
	return keywords
}

func (p *Planner) generateSteps(goal string, gt goalType, profile models.RepoProfile, targets []models.ModuleNode, mem *models.RepoMemory) []models.PlanStep {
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

	if mem != nil && mem.ArchitectureSummary != "" {
		addStep("Load architecture context", "Review stored architecture understanding from prior scans")
	}

	if len(targets) > 0 {
		names := make([]string, 0, len(targets))
		for _, t := range targets {
			names = append(names, t.Name)
		}
		addStep("Scope target modules", fmt.Sprintf("Focus on: %s", strings.Join(names, ", ")))
	} else {
		addStep("Analyze workspace", fmt.Sprintf("Review the %s codebase structure and understand current state", profile.Name))
	}

	switch gt {
	case goalCreate:
		addStep("Design implementation approach", "Plan the new feature: identify files to create/modify, interfaces, data flow")
		addStep("Implement changes", "Write code following project conventions and module boundaries")
		if len(targets) > 1 {
			addStep("Wire cross-module integration", "Connect changes across module boundaries if needed")
		}

	case goalFix:
		addStep("Locate root cause", "Trace the bug through relevant modules and identify the source")
		addStep("Implement minimal fix", "Apply the smallest correct change that resolves the issue")
		addStep("Add regression guard", "Add or update tests to prevent recurrence")

	case goalRefactor:
		addStep("Map refactoring targets", "Identify code that needs restructuring and plan safe transformations")
		addStep("Apply refactoring", "Restructure code while preserving all observable behavior")
		addStep("Verify behavioral equivalence", "Confirm refactored code produces identical results")

	case goalTest:
		addStep("Identify test gaps", "Find untested code paths and missing edge cases")
		addStep("Write test cases", "Create comprehensive tests with clear assertions")

	case goalDocs:
		addStep("Audit documentation gaps", "Identify missing or outdated documentation")
		addStep("Write documentation", "Create clear, accurate documentation following project conventions")

	case goalDeploy:
		addStep("Pre-deploy checks", "Verify all tests pass and code is in a deployable state")
		addStep("Prepare release", "Update versions, changelogs, and deployment configurations")

	default:
		addStep("Plan approach", "Analyze the goal and determine the best implementation strategy")
		addStep("Implement changes", "Execute the planned modifications")
	}

	if profile.TestCmd != "" && gt != goalTest {
		addStep("Run tests", fmt.Sprintf("Execute: %s", profile.TestCmd))
	}

	if profile.LintCmd != "" {
		addStep("Run lint checks", fmt.Sprintf("Execute: %s", profile.LintCmd))
	}

	addStep("Verify and review", "Review all changes for correctness, completeness, and adherence to project standards")

	return steps
}

func (p *Planner) enrichStepsWithCommands(plan *models.Plan, profile models.RepoProfile, targets []models.ModuleNode) {
	for i := range plan.Steps {
		step := &plan.Steps[i]
		titleLower := strings.ToLower(step.Title)

		if strings.Contains(titleLower, "run tests") && profile.TestCmd != "" {
			step.Command = profile.TestCmd
		}
		if strings.Contains(titleLower, "run lint") && profile.LintCmd != "" {
			step.Command = profile.LintCmd
		}

		if len(targets) > 0 {
			for _, t := range targets {
				if strings.Contains(titleLower, "scope") || strings.Contains(titleLower, "target") {
					step.TargetPath = t.Path
					break
				}
			}
		}
	}
}

func (p *Planner) recommendAdapter(profile models.RepoProfile, gt goalType, priorAdapters []string) string {
	available := p.Registry.Available()
	all := p.Registry.All()

	if len(available) == 0 {
		if len(all) > 0 {
			return all[0].Name()
		}
		return "cursor-cli"
	}

	adapterScores := make(map[string]int)
	for _, a := range available {
		adapterScores[a.Name()] = 10

		caps := a.Capabilities()
		capSet := make(map[adapters.Capability]bool)
		for _, c := range caps {
			capSet[c] = true
		}

		if gt == goalCreate || gt == goalRefactor {
			if capSet[adapters.CapMultiFile] {
				adapterScores[a.Name()] += 5
			}
		}
		if capSet[adapters.CapShell] {
			adapterScores[a.Name()] += 2
		}
		if capSet[adapters.CapStreaming] {
			adapterScores[a.Name()] += 1
		}

		for _, prior := range priorAdapters {
			if a.Name() == prior {
				adapterScores[a.Name()] += 3
				break
			}
		}
	}

	best := available[0].Name()
	bestScore := 0
	for name, score := range adapterScores {
		if score > bestScore {
			bestScore = score
			best = name
		}
	}

	return best
}

func (p *Planner) assessRisks(goal string, profile models.RepoProfile, targets []models.ModuleNode, priorTargets []string) []string {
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

	if len(targets) > 3 {
		risks = append(risks, fmt.Sprintf("Wide blast radius: %d modules affected — consider incremental approach", len(targets)))
	}

	for _, t := range targets {
		if t.IsWorkspace {
			risks = append(risks, fmt.Sprintf("Workspace root '%s' targeted — changes may cascade to all members", t.Name))
		}
		if len(t.Dependents) > 3 {
			risks = append(risks, fmt.Sprintf("Module '%s' has %d dependents — test downstream impact", t.Name, len(t.Dependents)))
		}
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
	if profile.ModuleCount > 0 {
		parts = append(parts, fmt.Sprintf("%d modules", profile.ModuleCount))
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
	if len(plan.TargetModules) > 0 {
		b.WriteString(fmt.Sprintf("  Targets: %s\n", strings.Join(plan.TargetModules, ", ")))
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
		if step.Command != "" {
			b.WriteString(fmt.Sprintf("         cmd: %s\n", step.Command))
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
