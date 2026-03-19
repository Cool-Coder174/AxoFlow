package adapters

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/axoflow/axoflow/internal/adapters/runner"
)

type OpenCode struct {
	runner *runner.ProcessRunner
}

func NewOpenCode() *OpenCode {
	return &OpenCode{runner: runner.NewProcessRunner()}
}

func (o *OpenCode) Name() string        { return "opencode" }
func (o *OpenCode) DisplayName() string { return "OpenCode" }

func (o *OpenCode) Detect() bool {
	_, err := exec.LookPath("opencode")
	return err == nil
}

func (o *OpenCode) Healthcheck(ctx context.Context) Health {
	path, err := exec.LookPath("opencode")
	if err != nil {
		return Health{Status: HealthMissing, Detail: "opencode not found in PATH"}
	}
	version := o.runner.AdapterVersion("opencode")
	if version == "" {
		version = "detected"
	}
	return Health{Status: HealthOK, Version: version, Detail: fmt.Sprintf("found at %s", path)}
}

func (o *OpenCode) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapShell}
}

func (o *OpenCode) BuildPrompt(goal string, repoContext string, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

func (o *OpenCode) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return o.RunPlanStepInDir(ctx, prompt, "", false)
}

func (o *OpenCode) RunPlanStepInDir(ctx context.Context, prompt string, workDir string, dryRun bool) (StepResult, error) {
	result := o.runner.Execute(ctx, "opencode", prompt, runner.InvocationConfig{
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
