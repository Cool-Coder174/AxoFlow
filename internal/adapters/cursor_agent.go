package adapters

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
)

// CursorAgent is the adapter interface stub for the Cursor Agent CLI. The
// concrete process boundary lives in internal/cursoragent because it is a
// plan-level runner (one process per approved plan), not a step-level
// adapter. This stub exists so the planner, doctor, and TUI can present
// health, capabilities, and detection state uniformly with any future
// adapters.
type CursorAgent struct{}

// NewCursorAgent constructs the stub adapter.
func NewCursorAgent() *CursorAgent { return &CursorAgent{} }

// Name is the canonical adapter identifier used in plans and CLI flags.
func (c *CursorAgent) Name() string        { return "cursor-agent" }
func (c *CursorAgent) DisplayName() string { return "Cursor Agent" }

// Detect looks up the documented `agent` binary in PATH.
func (c *CursorAgent) Detect() bool {
	_, err := exec.LookPath("agent")
	return err == nil
}

// Healthcheck reports whether the agent binary is present. Version
// probing is done best-effort; failures do not mark the adapter unhealthy
// because some agent builds do not expose --version.
func (c *CursorAgent) Healthcheck(ctx context.Context) Health {
	path, err := exec.LookPath("agent")
	if err != nil {
		return Health{
			Status: HealthMissing,
			Detail: "cursor agent CLI not found in PATH (install with `curl https://cursor.com/install -fsS | bash`)",
		}
	}
	version := "detected"
	out, verr := exec.CommandContext(ctx, "agent", "--version").Output()
	if verr == nil {
		version = strings.TrimSpace(string(out))
	}
	return Health{Status: HealthOK, Version: version, Detail: fmt.Sprintf("found at %s", path)}
}

// Capabilities describes what the agent can be asked to do. Streaming is
// always true because the boundary uses stream-json.
func (c *CursorAgent) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapShell, CapMultiFile, CapStreaming}
}

// BuildPrompt is unused for the plan-level runner but implemented so this
// adapter satisfies the Adapter interface. The concrete prompt is built
// by internal/cursoragent.BuildPrompt against the full plan.
func (c *CursorAgent) BuildPrompt(goal, repoContext, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

// RunPlanStep is never invoked in the MVP path — the workflow selects
// the plan-level cursoragent.Runner. This method returns an explicit
// error so a misconfiguration cannot silently fall through to shell exec.
func (c *CursorAgent) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return StepResult{
		Success: false,
		Error:   "cursor-agent is a plan-level runner; call internal/cursoragent.Runner instead of adapter.RunPlanStep",
		ExecResult: &models.AdapterExecutionResult{
			AdapterName: c.Name(),
			ExitCode:    -1,
		},
	}, nil
}

// RunPlanStepInDir mirrors RunPlanStep with the same explicit refusal so
// any legacy caller receives a clear signal rather than a partial run.
func (c *CursorAgent) RunPlanStepInDir(ctx context.Context, prompt, workDir string, dryRun bool) (StepResult, error) {
	return c.RunPlanStep(ctx, prompt)
}
