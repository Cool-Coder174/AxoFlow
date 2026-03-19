package adapters

import "context"

type Capability string

const (
	CapGenerate   Capability = "generate"
	CapEdit       Capability = "edit"
	CapChat       Capability = "chat"
	CapShell      Capability = "shell"
	CapMultiFile  Capability = "multi_file"
	CapStreaming   Capability = "streaming"
)

type HealthStatus string

const (
	HealthOK      HealthStatus = "ok"
	HealthMissing HealthStatus = "missing"
	HealthError   HealthStatus = "error"
)

type Health struct {
	Status  HealthStatus `json:"status"`
	Version string       `json:"version,omitempty"`
	Detail  string       `json:"detail,omitempty"`
}

type StepResult struct {
	Success bool   `json:"success"`
	Output  string `json:"output"`
	Error   string `json:"error,omitempty"`
}

type Adapter interface {
	Name() string
	DisplayName() string
	Detect() bool
	Healthcheck(ctx context.Context) Health
	Capabilities() []Capability
	BuildPrompt(goal string, context string, step string) string
	RunPlanStep(ctx context.Context, prompt string) (StepResult, error)
}
