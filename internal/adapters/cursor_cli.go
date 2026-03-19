package adapters

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/axoflow/axoflow/internal/adapters/runner"
)

type CursorCLI struct {
	runner *runner.ProcessRunner
}

func NewCursorCLI() *CursorCLI {
	return &CursorCLI{runner: runner.NewProcessRunner()}
}

func (c *CursorCLI) Name() string        { return "cursor-cli" }
func (c *CursorCLI) DisplayName() string { return "Cursor CLI" }

func (c *CursorCLI) Detect() bool {
	_, err := exec.LookPath("cursor")
	return err == nil
}

func (c *CursorCLI) Healthcheck(ctx context.Context) Health {
	path, err := exec.LookPath("cursor")
	if err != nil {
		return Health{Status: HealthMissing, Detail: "cursor not found in PATH"}
	}
	version := c.runner.AdapterVersion("cursor-cli")
	if version == "" {
		version = "detected"
	}
	return Health{Status: HealthOK, Version: version, Detail: fmt.Sprintf("found at %s", path)}
}

func (c *CursorCLI) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapMultiFile}
}

func (c *CursorCLI) BuildPrompt(goal string, repoContext string, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

func (c *CursorCLI) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return c.RunPlanStepInDir(ctx, prompt, "", false)
}

func (c *CursorCLI) RunPlanStepInDir(ctx context.Context, prompt string, workDir string, dryRun bool) (StepResult, error) {
	result := c.runner.Execute(ctx, "cursor-cli", prompt, runner.InvocationConfig{
		WorkDir: workDir,
		DryRun:  dryRun,
	})
	return StepResult{
		Success:    result.Success,
		Output:     result.Stdout,
		Error:      result.Error,
		ExecResult: &result,
	}, nil
}
