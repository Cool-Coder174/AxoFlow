package adapters

import (
	"context"
	"fmt"
	"os/exec"
)

type ClaudeCode struct{}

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
	return Health{Status: HealthOK, Version: "detected", Detail: fmt.Sprintf("found at %s", path)}
}

func (c *ClaudeCode) Capabilities() []Capability {
	return []Capability{CapGenerate, CapEdit, CapChat, CapShell, CapMultiFile, CapStreaming}
}

func (c *ClaudeCode) BuildPrompt(goal string, repoContext string, step string) string {
	return fmt.Sprintf("Goal: %s\nContext: %s\nStep: %s", goal, repoContext, step)
}

func (c *ClaudeCode) RunPlanStep(ctx context.Context, prompt string) (StepResult, error) {
	return StepResult{
		Success: true,
		Output:  fmt.Sprintf("[claude-code] Would execute: %s", truncate(prompt, 120)),
	}, nil
}
