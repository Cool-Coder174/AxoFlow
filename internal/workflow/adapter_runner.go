package workflow

import (
	"context"
	"fmt"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

// AdapterRunner is a workflow.Runner that drives execution through the
// registered adapters. It is the default in-process runner used by the
// CLI and TUI; the F4 Cursor Agent runner replaces the cursor-cli path
// with the documented `agent` process contract.
type AdapterRunner struct {
	Store    *db.Store
	Registry *adapters.Registry
}

// NewAdapterRunner constructs a runner bound to a store and adapter
// registry. Both are required for the runner to record events and locate
// the adapter to invoke.
func NewAdapterRunner(store *db.Store, reg *adapters.Registry) *AdapterRunner {
	return &AdapterRunner{Store: store, Registry: reg}
}

// Run drives each plan step through the adapter's RunPlanStepInDir. On
// step failure the run is marked failed with reason adapter_failed and
// subsequent steps are skipped so we do not compound partial state.
func (r *AdapterRunner) Run(ctx context.Context, plan models.Plan, run *models.Run, opts ExecuteOptions) error {
	adapter, err := r.Registry.Get(plan.Adapter)
	if err != nil {
		run.Status = models.RunStatusFailed
		run.Reason = models.RunReasonAdapterMissing
		run.Error = fmt.Sprintf("adapter %s not registered", plan.Adapter)
		run.EndedAt = time.Now()
		return err
	}

	run.Status = models.RunStatusRunning
	_ = r.Store.SaveRun(*run)
	r.logEvent(run.ID, plan.ID, "", models.EventRunStarted, "Run started")

	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	allOK := true
	sawEdit := false
	for i := range plan.Steps {
		step := &plan.Steps[i]

		if err := runCtx.Err(); err != nil {
			run.Status = classifyCtxErr(err)
			run.Reason = classifyCtxReason(err)
			run.Error = err.Error()
			run.ChangesMayExist = sawEdit
			run.EndedAt = time.Now()
			return err
		}

		step.Status = models.StepStatusRunning
		r.logEvent(run.ID, plan.ID, step.ID, models.EventStepStarted, fmt.Sprintf("Step %d: %s", step.Order, step.Title))

		prompt := adapter.BuildPrompt(plan.Goal, plan.RepoSummary, step.Description)
		workDir := plan.RepoPath
		result, stepErr := adapter.RunPlanStepInDir(runCtx, prompt, workDir, opts.DryRun)

		if r.Store != nil && result.ExecResult != nil {
			result.ExecResult.StepID = step.ID
			_ = r.Store.SaveExecutionResult(run.ID, *result.ExecResult)
		}

		if !opts.DryRun {
			sawEdit = true
		}

		if stepErr != nil || !result.Success {
			step.Status = models.StepStatusFailed
			errMsg := "step execution failed"
			if stepErr != nil {
				errMsg = stepErr.Error()
			} else if result.Error != "" {
				errMsg = result.Error
			}
			r.logEvent(run.ID, plan.ID, step.ID, models.EventStepFailed, errMsg)
			run.Status = models.RunStatusFailed
			run.Reason = models.RunReasonAdapterFailed
			run.Error = errMsg
			run.ChangesMayExist = sawEdit
			run.EndedAt = time.Now()
			allOK = false
			break
		}
		step.Status = models.StepStatusDone
		r.logEvent(run.ID, plan.ID, step.ID, models.EventStepDone, "Completed: "+step.Title)
	}

	if allOK {
		run.Status = models.RunStatusDone
		run.EndedAt = time.Now()
		r.logEvent(run.ID, plan.ID, "", models.EventRunDone, "Run completed successfully")
	} else {
		r.logEvent(run.ID, plan.ID, "", models.EventRunFailed, run.Error)
	}
	return nil
}

func (r *AdapterRunner) logEvent(runID, planID, stepID string, kind models.EventKind, msg string) {
	if r.Store == nil {
		return
	}
	_ = r.Store.SaveEvent(models.Event{
		ID:        uuid.New().String(),
		RunID:     runID,
		PlanID:    planID,
		StepID:    stepID,
		Kind:      kind,
		Message:   msg,
		CreatedAt: time.Now(),
	})
}

func classifyCtxErr(err error) models.RunStatus {
	switch err {
	case context.Canceled:
		return models.RunStatusCancelled
	case context.DeadlineExceeded:
		return models.RunStatusAborted
	}
	return models.RunStatusFailed
}

func classifyCtxReason(err error) models.RunReason {
	switch err {
	case context.Canceled:
		return models.RunReasonCancelled
	case context.DeadlineExceeded:
		return models.RunReasonTimeout
	}
	return models.RunReasonInternalError
}
