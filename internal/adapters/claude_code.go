package adapters

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/axoflow/axoflow/internal/adapters/runner"
)

type ClaudeCode struct {
	runner *runner.ProcessRunner
}

func NewClaudeCode() *ClaudeCode {
	return &ClaudeCode{runner: runner.NewProcessRunner()}
}

func (c *ClaudeCode) Name() string        { return "claude-code" }
func (c *ClaudeCode) DisplayName() string { return "Claude Code" }

func (c *ClaudeCode) Detect() bool {
	_, err := exec.LookPath("claude")
	return err == nil
}

func (c *ClaudeCode) Healthcheck(ctx context.Context) Health {
	path, err := exec.LookPath("claude")
	if err != nil {
		return Health{Status: HealthMissing, Detail: "claude not found in PATH"}
	}
	version := c.runner.AdapterVersion("claude-code")
	if version == "" {
		version = "detected"
	}
	return Health{Status: HealthOK, Version: version, Detail: fmt.Sprintf("found at %s", path)}
}

func (c *ClaudeCode) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapShell, CapMultiFile, CapStreaming}
}

func (c *ClaudeCode) BuildPrompt(goal string, repoContext string, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

func (c *ClaudeCode) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return c.RunPlanStepInDir(ctx, prompt, "", false)
}

func (c *ClaudeCode) RunPlanStepInDir(ctx context.Context, prompt string, workDir string, dryRun bool) (StepResult, error) {
	result := c.runner.Execute(ctx, "claude-code", prompt, runner.InvocationConfig{
		WorkDir: workDir,
		DryRun:  dryRun,
		NoWrite: true,
	})
	return StepResult{
		Success:    result.Success,
		Output:     result.Stdout,
		Error:      result.Error,
		ExecResult: &result,
	}, nil
}
