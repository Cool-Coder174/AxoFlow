package runs

import (
	"context"
	"fmt"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

type Runner struct {
	Store    *db.Store
	Registry *adapters.Registry
	DryRun   bool
}

func New(store *db.Store, registry *adapters.Registry) *Runner {
	return &Runner{Store: store, Registry: registry}
}

func (r *Runner) Execute(ctx context.Context, plan *models.Plan) (models.Run, error) {
	run := models.Run{
		ID:        uuid.New().String(),
		PlanID:    plan.ID,
		Adapter:   plan.Adapter,
		Status:    models.RunStatusRunning,
		DryRun:    r.DryRun,
		StartedAt: time.Now(),
	}

	if r.Store != nil {
		_ = r.Store.SaveRun(run)
		r.logEvent(run.ID, plan.ID, "", models.EventRunStarted, "Run started")
	}

	adapter, err := r.Registry.Get(plan.Adapter)
	if err != nil {
		run.Status = models.RunStatusFailed
		run.Error = fmt.Sprintf("adapter not found: %s", plan.Adapter)
		run.EndedAt = time.Now()
		if r.Store != nil {
			_ = r.Store.SaveRun(run)
			r.logEvent(run.ID, plan.ID, "", models.EventRunFailed, run.Error)
		}
		return run, fmt.Errorf("adapter %s: %w", plan.Adapter, err)
	}

	plan.Status = models.PlanStatusRunning
	if r.Store != nil {
		_ = r.Store.SavePlan(*plan)
	}

	allSucceeded := true
	for i := range plan.Steps {
		step := &plan.Steps[i]
		step.Status = models.StepStatusRunning

		if r.Store != nil {
			r.logEvent(run.ID, plan.ID, step.ID, models.EventStepStarted,
				fmt.Sprintf("Step %d: %s", step.Order, step.Title))
		}

		prompt := adapter.BuildPrompt(plan.Goal, plan.RepoSummary, step.Description)

		workDir := plan.RepoPath
		if step.TargetPath != "" {
			workDir = step.TargetPath
		}

		result, stepErr := adapter.RunPlanStepInDir(ctx, prompt, workDir, r.DryRun)

		if r.Store != nil && result.ExecResult != nil {
			result.ExecResult.StepID = step.ID
			_ = r.Store.SaveExecutionResult(run.ID, *result.ExecResult)
		}

		if stepErr != nil || !result.Success {
			step.Status = models.StepStatusFailed
			errMsg := "step execution failed"
			if stepErr != nil {
				errMsg = stepErr.Error()
			} else if result.Error != "" {
				errMsg = result.Error
			}

			allSucceeded = false

			if r.Store != nil {
				r.logEvent(run.ID, plan.ID, step.ID, models.EventStepFailed, errMsg)
			}
			continue
		}

		step.Status = models.StepStatusDone
		if r.Store != nil {
			r.logEvent(run.ID, plan.ID, step.ID, models.EventStepDone,
				fmt.Sprintf("Completed: %s", step.Title))

			if result.ExecResult != nil {
				r.logEvent(run.ID, plan.ID, step.ID, models.EventAdapterCall,
					fmt.Sprintf("Adapter: %s, exit: %d, duration: %s",
						result.ExecResult.AdapterName,
						result.ExecResult.ExitCode,
						result.ExecResult.Duration.Round(time.Millisecond)))
			}
		}
	}

	if allSucceeded {
		run.Status = models.RunStatusDone
		plan.Status = models.PlanStatusDone
	} else {
		run.Status = models.RunStatusFailed
		plan.Status = models.PlanStatusFailed
	}
	run.EndedAt = time.Now()

	if r.Store != nil {
		_ = r.Store.SaveRun(run)
		_ = r.Store.SavePlan(*plan)
		if allSucceeded {
			r.logEvent(run.ID, plan.ID, "", models.EventRunDone, "Run completed successfully")
		} else {
			r.logEvent(run.ID, plan.ID, "", models.EventRunFailed, "Run completed with failures")
		}
	}

	return run, nil
}

func (r *Runner) logEvent(runID, planID, stepID string, kind models.EventKind, msg string) {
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
