package adapters

import (
	"context"
	"fmt"
	"os/exec"
)

type CursorCLI struct{}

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
	return Health{Status: HealthOK, Version: "detected", Detail: fmt.Sprintf("found at %s", path)}
}

func (c *CursorCLI) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapMultiFile}
}

func (c *CursorCLI) BuildPrompt(goal string, repoContext string, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

func (c *CursorCLI) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return StepResult{
		Success: true,
		Output:  fmt.Sprintf("[cursor-cli] Would execute: %s", truncate(prompt, 120)),
	}, nil
}
