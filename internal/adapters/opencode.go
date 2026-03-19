package adapters

import (
	"context"
	"fmt"
	"os/exec"
)

type OpenCode struct{}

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
	return Health{Status: HealthOK, Version: "detected", Detail: fmt.Sprintf("found at %s", path)}
}

func (o *OpenCode) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapShell}
}

func (o *OpenCode) BuildPrompt(goal string, repoContext string, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

func (o *OpenCode) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return StepResult{
		Success: true,
		Output:  fmt.Sprintf("[opencode] Would execute: %s", truncate(prompt, 120)),
	}, nil
}
