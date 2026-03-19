package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/models"
)

type InvocationConfig struct {
	Executable string
	Args       []string
	WorkDir    string
	Env        []string
	Timeout    time.Duration
	DryRun     bool
	NoWrite    bool
}

type ProcessRunner struct {
	configs map[string]AdapterStrategy
}

type AdapterStrategy struct {
	Executable   string
	DetectCmd    string
	PromptFlag   string
	PrintFlag    string
	NoWriteFlag  string
	ExtraArgs    []string
	SupportsJSON bool
}

func NewProcessRunner() *ProcessRunner {
	return &ProcessRunner{
		configs: map[string]AdapterStrategy{
			"cursor-cli": {
				Executable:  "cursor",
				DetectCmd:   "cursor --version",
				PromptFlag:  "--message",
				PrintFlag:   "--print",
				NoWriteFlag: "",
				ExtraArgs:   []string{},
			},
			"claude-code": {
				Executable:   "claude",
				DetectCmd:    "claude --version",
				PromptFlag:   "--print",
				PrintFlag:    "--print",
				NoWriteFlag:  "--no-write",
				ExtraArgs:    []string{},
				SupportsJSON: true,
			},
			"opencode": {
				Executable:  "opencode",
				DetectCmd:   "opencode version",
				PromptFlag:  "--prompt",
				PrintFlag:   "",
				ExtraArgs:   []string{},
			},
		},
	}
}

func (r *ProcessRunner) GetStrategy(adapterName string) (AdapterStrategy, bool) {
	s, ok := r.configs[adapterName]
	return s, ok
}

func (r *ProcessRunner) Execute(ctx context.Context, adapterName string, prompt string, cfg InvocationConfig) models.AdapterExecutionResult {
	result := models.AdapterExecutionResult{
		AdapterName: adapterName,
		StepID:      cfg.WorkDir,
		DryRun:      cfg.DryRun,
	}

	strategy, ok := r.configs[adapterName]
	if !ok {
		result.Error = fmt.Sprintf("no strategy configured for adapter: %s", adapterName)
		return result
	}

	execPath, err := exec.LookPath(strategy.Executable)
	if err != nil {
		result.Error = fmt.Sprintf("executable not found: %s", strategy.Executable)
		return result
	}

	result.Events = append(result.Events, models.ExecutionEvent{
		Timestamp: time.Now(),
		Kind:      "adapter.resolved",
		Message:   fmt.Sprintf("Found %s at %s", adapterName, execPath),
	})

	args := buildArgs(strategy, prompt, cfg)

	if cfg.DryRun {
		result.Success = true
		result.Stdout = fmt.Sprintf("[dry-run] Would execute: %s %s", execPath, strings.Join(args, " "))
		result.Events = append(result.Events, models.ExecutionEvent{
			Timestamp: time.Now(),
			Kind:      "adapter.dry_run",
			Message:   result.Stdout,
		})
		return result
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result.Events = append(result.Events, models.ExecutionEvent{
		Timestamp: time.Now(),
		Kind:      "adapter.invoke",
		Message:   fmt.Sprintf("Invoking: %s %s", strategy.Executable, strings.Join(args, " ")),
	})

	start := time.Now()
	cmd := exec.CommandContext(execCtx, execPath, args...)

	if cfg.WorkDir != "" {
		cmd.Dir = cfg.WorkDir
	}

	cmd.Env = append(os.Environ(), cfg.Env...)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	result.Duration = time.Since(start)
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
		}
		result.Error = err.Error()
		result.Success = false
		result.Events = append(result.Events, models.ExecutionEvent{
			Timestamp: time.Now(),
			Kind:      "adapter.error",
			Message:   fmt.Sprintf("Process exited with code %d: %s", result.ExitCode, err.Error()),
		})
	} else {
		result.ExitCode = 0
		result.Success = true
		result.Events = append(result.Events, models.ExecutionEvent{
			Timestamp: time.Now(),
			Kind:      "adapter.complete",
			Message:   fmt.Sprintf("Process completed in %s", result.Duration.Round(time.Millisecond)),
		})
	}

	return result
}

func buildArgs(strategy AdapterStrategy, prompt string, cfg InvocationConfig) []string {
	var args []string

	args = append(args, strategy.ExtraArgs...)

	if cfg.NoWrite && strategy.NoWriteFlag != "" {
		args = append(args, strategy.NoWriteFlag)
	}

	switch strategy.Executable {
	case "claude":
		if strategy.PrintFlag != "" {
			args = append(args, strategy.PrintFlag)
		}
		args = append(args, prompt)
	case "cursor":
		if strategy.PromptFlag != "" {
			args = append(args, strategy.PromptFlag, prompt)
		}
	case "opencode":
		if strategy.PromptFlag != "" {
			args = append(args, strategy.PromptFlag, prompt)
		}
	default:
		if strategy.PromptFlag != "" {
			args = append(args, strategy.PromptFlag, prompt)
		} else {
			args = append(args, prompt)
		}
	}

	return args
}

func (r *ProcessRunner) DetectAdapter(adapterName string) bool {
	strategy, ok := r.configs[adapterName]
	if !ok {
		return false
	}
	_, err := exec.LookPath(strategy.Executable)
	return err == nil
}

func (r *ProcessRunner) AdapterVersion(adapterName string) string {
	strategy, ok := r.configs[adapterName]
	if !ok {
		return ""
	}
	if strategy.DetectCmd == "" {
		return ""
	}
	parts := strings.Fields(strategy.DetectCmd)
	cmd := exec.Command(parts[0], parts[1:]...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
