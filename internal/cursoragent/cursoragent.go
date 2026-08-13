// Package cursoragent invokes the Cursor Agent CLI as the concrete
// execution boundary for approved plans. It implements the workflow.Runner
// interface with a single-process-per-plan model: the entire approved
// plan (goal, steps, targets, constraints, verification checklist) is
// compiled into one prompt and delivered to the `agent` binary. This
// keeps AxoFlow authoritative over what work is performed while letting
// the agent maintain conversational context across steps.
//
// The documented Cursor Agent contract (as of the MVP) is:
//
//	agent -p --workspace <root> --output-format stream-json --stream-partial-output
//
// Live runs additionally pass --force --trust to accept the AxoFlow
// approval as authorization for the child process. Dry runs never invoke
// the binary; they render the argv and prompt for operator inspection.
package cursoragent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/workflow"
	"github.com/google/uuid"
)

// Binary is the executable name for the Cursor Agent CLI. Tests substitute
// this via WithBinary to point at a fake `agent` implementation.
const Binary = "agent"

// AdapterName is the plan.Adapter value AxoFlow uses to route to this
// boundary. Every approved plan produced by the deterministic planner
// carries this string, and the CLI selects this runner accordingly.
const AdapterName = "cursor-agent"

// maxCapturedOutput caps how much stdout/stderr from the child we keep
// in memory and persist. NDJSON events are parsed as they stream so the
// full transcript is never buffered; this bound applies only to the last
// slice of raw output surfaced in errors and diagnostics.
const maxCapturedOutput = 64 * 1024 // 64 KiB

// Runner is the workflow.Runner that spawns a single `agent` process per
// approved plan. It is stateless across runs; a fresh Runner per plan
// invocation is inexpensive.
type Runner struct {
	Store  *db.Store
	Binary string
	// Extra args prepended to every invocation. Tests use this to inject
	// harness flags; production leaves it empty.
	ExtraArgs []string
}

// NewRunner constructs a Runner with the default agent binary. The store
// is optional but recommended; when nil, events are not persisted.
func NewRunner(store *db.Store) *Runner {
	return &Runner{Store: store, Binary: Binary}
}

// WithBinary returns a Runner that invokes the given binary instead of
// the default `agent`. Tests use this to swap in a fake executable.
func (r *Runner) WithBinary(bin string) *Runner {
	clone := *r
	clone.Binary = bin
	return &clone
}

// Run implements workflow.Runner. It builds the prompt, spawns the agent
// (or renders it in dry-run mode), streams NDJSON events into the store,
// and produces a terminal status. Timeout defaults to 30 minutes when the
// caller passes zero, matching the plan's declared envelope.
func (r *Runner) Run(ctx context.Context, plan models.Plan, run *models.Run, opts workflow.ExecuteOptions) error {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	prompt := BuildPrompt(plan)
	args := BuildArgs(plan, opts.DryRun)

	if opts.DryRun {
		run.Status = models.RunStatusDone
		run.EndedAt = time.Now()
		r.logEvent(run.ID, plan.ID, "", "adapter.dry_run",
			fmt.Sprintf("would exec: %s %s", r.effectiveBinary(), strings.Join(args, " ")))
		r.logEvent(run.ID, plan.ID, "", string(models.EventRunDone), "dry-run complete; agent was not invoked")
		return nil
	}

	// Resolve the binary before spawning so a missing agent is reported
	// with a specific reason instead of a generic exec failure.
	if _, err := exec.LookPath(r.effectiveBinary()); err != nil {
		run.Status = models.RunStatusFailed
		run.Reason = models.RunReasonAdapterMissing
		run.Error = fmt.Sprintf("cursor agent binary %q not found in PATH", r.effectiveBinary())
		run.EndedAt = time.Now()
		return errors.New(run.Error)
	}

	run.Status = models.RunStatusRunning
	if r.Store != nil {
		_ = r.Store.SaveRun(*run)
	}
	r.logEvent(run.ID, plan.ID, "", string(models.EventRunStarted),
		fmt.Sprintf("invoking %s %s", r.effectiveBinary(), strings.Join(args, " ")))

	cmd := exec.CommandContext(runCtx, r.effectiveBinary(), args...)
	cmd.Dir = plan.RepoPath
	cmd.Stdin = strings.NewReader(prompt)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return r.terminate(run, models.RunStatusFailed, models.RunReasonInternalError, fmt.Errorf("stdout pipe: %w", err), false)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return r.terminate(run, models.RunStatusFailed, models.RunReasonInternalError, fmt.Errorf("stderr pipe: %w", err), false)
	}

	if err := cmd.Start(); err != nil {
		// If the parent context was cancelled/expired before we could
		// spawn, classify the failure as cancellation/timeout rather than
		// an opaque adapter failure so operator diagnostics are accurate.
		if ctxErr := runCtx.Err(); ctxErr != nil {
			status := models.RunStatusAborted
			reason := models.RunReasonTimeout
			if errors.Is(ctxErr, context.Canceled) {
				status = models.RunStatusCancelled
				reason = models.RunReasonCancelled
			}
			return r.terminate(run, status, reason, ctxErr, false)
		}
		return r.terminate(run, models.RunStatusFailed, models.RunReasonAdapterFailed, fmt.Errorf("start: %w", err), false)
	}

	sawEdit := false
	var wg sync.WaitGroup
	wg.Add(2)

	var tailStderr strings.Builder
	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if tailStderr.Len() < maxCapturedOutput {
				tailStderr.WriteString(line)
				tailStderr.WriteString("\n")
			}
			r.logEvent(run.ID, plan.ID, "", "agent.stderr", line)
		}
	}()

	go func() {
		defer wg.Done()
		reader := bufio.NewReader(stdout)
		for {
			line, readErr := reader.ReadString('\n')
			line = strings.TrimRight(line, "\r\n")
			if line != "" {
				ev, parseErr := ParseNDJSON(line)
				if parseErr != nil {
					r.logEvent(run.ID, plan.ID, "", "agent.stdout", line)
				} else {
					if ev.Kind == "tool_call" || ev.Kind == "edit" || ev.Kind == "file_write" {
						sawEdit = true
					}
					kind := "agent." + ev.Kind
					if kind == "agent." {
						kind = "agent.event"
					}
					r.logEvent(run.ID, plan.ID, "", kind, ev.Message)
				}
			}
			if readErr != nil {
				if !errors.Is(readErr, io.EOF) {
					r.logEvent(run.ID, plan.ID, "", "agent.stdout_error", readErr.Error())
				}
				return
			}
		}
	}()

	waitErr := cmd.Wait()
	wg.Wait()

	if ctxErr := runCtx.Err(); ctxErr != nil {
		status := models.RunStatusAborted
		reason := models.RunReasonTimeout
		if errors.Is(ctxErr, context.Canceled) {
			status = models.RunStatusCancelled
			reason = models.RunReasonCancelled
		}
		run.ChangesMayExist = sawEdit || cmd.ProcessState != nil
		return r.terminate(run, status, reason, ctxErr, run.ChangesMayExist)
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			run.ChangesMayExist = sawEdit
			return r.terminate(run,
				models.RunStatusFailed,
				models.RunReasonAdapterFailed,
				fmt.Errorf("agent exit %d: %s", exitErr.ExitCode(), truncate(tailStderr.String(), 512)),
				run.ChangesMayExist)
		}
		return r.terminate(run, models.RunStatusFailed, models.RunReasonAdapterFailed, waitErr, sawEdit)
	}

	run.Status = models.RunStatusDone
	run.EndedAt = time.Now()
	r.logEvent(run.ID, plan.ID, "", string(models.EventRunDone), "agent completed successfully")
	return nil
}

func (r *Runner) terminate(run *models.Run, status models.RunStatus, reason models.RunReason, err error, changes bool) error {
	run.Status = status
	run.Reason = reason
	run.Error = err.Error()
	run.ChangesMayExist = changes
	run.EndedAt = time.Now()
	if r.Store != nil {
		_ = r.Store.SaveRun(*run)
	}
	r.logEvent(run.ID, run.PlanID, "", string(models.EventRunFailed), err.Error())
	return err
}

func (r *Runner) effectiveBinary() string {
	if r.Binary == "" {
		return Binary
	}
	return r.Binary
}

func (r *Runner) logEvent(runID, planID, stepID string, kind string, msg string) {
	if r.Store == nil {
		return
	}
	// Persisted messages are bounded so a chatty agent cannot exhaust disk.
	msg = truncate(msg, 4096)
	_ = r.Store.SaveEvent(models.Event{
		ID:        uuid.New().String(),
		RunID:     runID,
		PlanID:    planID,
		StepID:    stepID,
		Kind:      models.EventKind(kind),
		Message:   msg,
		CreatedAt: time.Now(),
	})
}

// AgentEvent is a parsed NDJSON line emitted by `agent`. The upstream
// event schema is evolving; we deliberately accept unknown fields and
// only surface a stable subset here.
type AgentEvent struct {
	Kind    string          `json:"type"`
	Message string          `json:"content"`
	Raw     json.RawMessage `json:"-"`
}

// ParseNDJSON decodes a single stream-json line. Malformed lines return
// an error so the caller can log them raw rather than dropping evidence.
func ParseNDJSON(line string) (AgentEvent, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return AgentEvent{}, errors.New("empty line")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return AgentEvent{}, err
	}
	var ev AgentEvent
	if v, ok := raw["type"]; ok {
		_ = json.Unmarshal(v, &ev.Kind)
	}
	if v, ok := raw["content"]; ok {
		_ = json.Unmarshal(v, &ev.Message)
	}
	if ev.Message == "" {
		if v, ok := raw["text"]; ok {
			_ = json.Unmarshal(v, &ev.Message)
		}
	}
	return ev, nil
}

// BuildArgs returns the argv for invoking the agent for a plan. Live runs
// pass --force --trust to authorize the child process based on AxoFlow
// approval; dry-run mode uses the same shape so callers can preview it.
func BuildArgs(plan models.Plan, dryRun bool) []string {
	args := []string{
		"-p",
		"--workspace", plan.RepoPath,
		"--output-format", "stream-json",
		"--stream-partial-output",
	}
	if !dryRun {
		args = append(args, "--force", "--trust")
	}
	return args
}

// BuildPrompt compiles the full approved plan into a single prompt for the
// agent. The template is intentionally verbose because the agent is the
// only actor that reads it and terseness has no upside here.
func BuildPrompt(plan models.Plan) string {
	var b strings.Builder
	b.WriteString("# AxoFlow Approved Plan\n\n")
	fmt.Fprintf(&b, "Goal: %s\n\n", plan.Goal)
	if plan.RepoSummary != "" {
		fmt.Fprintf(&b, "Repository: %s\n", plan.RepoSummary)
	}
	fmt.Fprintf(&b, "Repository root: %s\n", plan.RepoPath)
	if plan.RepoHead != "" {
		dirty := ""
		if plan.RepoDirty {
			dirty = " (dirty working tree at approval)"
		}
		fmt.Fprintf(&b, "Approved against HEAD: %s%s\n", plan.RepoHead, dirty)
	}
	fmt.Fprintf(&b, "Approved digest: %s\n\n", plan.ApprovedDigest)

	if len(plan.TargetPaths) > 0 {
		b.WriteString("Focus on the following paths (repo-relative):\n")
		for _, p := range plan.TargetPaths {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
		b.WriteString("\n")
	}

	b.WriteString("Steps (do these in order):\n")
	for _, step := range plan.Steps {
		fmt.Fprintf(&b, "  %d. %s\n", step.Order, step.Title)
		if step.Description != "" {
			fmt.Fprintf(&b, "     %s\n", step.Description)
		}
		if step.Command != "" {
			fmt.Fprintf(&b, "     command: %s\n", step.Command)
		}
		if step.TargetPath != "" {
			fmt.Fprintf(&b, "     target: %s\n", step.TargetPath)
		}
	}
	b.WriteString("\n")

	if len(plan.RiskNotes) > 0 {
		b.WriteString("Risks flagged during planning:\n")
		for _, r := range plan.RiskNotes {
			fmt.Fprintf(&b, "  - %s\n", r)
		}
		b.WriteString("\n")
	}

	b.WriteString("Constraints:\n")
	b.WriteString("  - Do not modify files outside the listed target paths.\n")
	b.WriteString("  - Do not delete or rename files unless the step explicitly requires it.\n")
	b.WriteString("  - Preserve existing tests; add tests for new behavior.\n")
	b.WriteString("  - Report progress before and after each step.\n")
	return b.String()
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
