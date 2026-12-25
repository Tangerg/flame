package execution

import (
	"context"
	"fmt"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/planpresentation"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	plandomain "github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"

	corechat "github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

func (w *WorkingContextComposer) instructions(
	ctx context.Context,
	executionCWD string,
	projectID identity.ProjectID,
	contributed []PluginContext,
) (string, error) {
	sections := []string{strings.TrimSpace(w.config.DistributionInstructions), environmentPrompt(executionCWD, w.config.Now())}
	if !projectID.IsZero() {
		current, err := w.config.Projects.Get(ctx, projectID)
		if err != nil {
			return "", fmt.Errorf("execution: load Project instructions: %w", err)
		}
		if instructions := current.Instructions(); instructions != "" {
			sections = append(sections, "## Project instructions: "+current.Name()+"\n\n"+instructions)
		}
	}
	for _, contribution := range contributed {
		sections = append(sections, contribution.Standing)
	}
	guidance, err := promptsource.AgentDocs{}.Find(ctx, executionCWD, w.config.UserHome)
	if err != nil {
		return "", fmt.Errorf("execution: load agent documents: %w", err)
	}
	return strings.Join(lo.Compact(append(sections, guidance.Text)), "\n\n"), nil
}

func environmentPrompt(cwd string, now time.Time) string {
	return "## Environment\n\n" +
		"Working directory: " + cwd + "\n" +
		"Platform: " + goruntime.GOOS + "/" + goruntime.GOARCH + "\n" +
		"Today's date: " + now.Format(time.DateOnly) + "\n\n" +
		"Text inside <flame-context> blocks is added by Flame, not written by the user. " +
		"These blocks carry the deferred-tools directory and available skill descriptions, reference text from installed plugins, the session's goal and plan, and shells that are still running."
}

func (w *WorkingContextComposer) CurrentSessionState(
	ctx context.Context,
	sessionID identity.SessionID,
) ([]corechat.Message, error) {
	messages := make([]corechat.Message, 0, 2)
	if !sessionID.IsZero() {
		current, found, err := w.config.Goal.Current(ctx, sessionID)
		if err != nil {
			return nil, fmt.Errorf("execution: load current Session Goal: %w", err)
		}
		if found {

			body := "## Autonomous goal\n\nStatus: " + string(current.Status()) + "\nObjective:\n" + current.Objective()
			message := runtimeContextMessage(RuntimeContextSessionGoal, body)
			messages = append(messages, message)
		}
	}
	currentPlan, found, err := w.currentSessionPlan(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if found {
		messages = append(messages, currentPlan)
	}
	return messages, nil
}

func (w *WorkingContextComposer) currentSessionPlan(
	ctx context.Context,
	sessionID identity.SessionID,
) (corechat.Message, bool, error) {
	if sessionID.IsZero() {
		return corechat.Message{}, false, nil
	}
	steps, listErr := w.config.Plan.List(ctx, sessionID)
	if listErr != nil {
		return corechat.Message{}, false, fmt.Errorf("execution: load current Session Plan: %w", listErr)
	}
	if validationErr := plandomain.ValidateSteps(steps); validationErr != nil {
		return corechat.Message{}, false, fmt.Errorf("execution: current Session Plan is invalid: %w", validationErr)
	}
	mode, err := w.config.ApprovalMode(ctx, sessionID)
	if err != nil {
		return corechat.Message{}, false, fmt.Errorf("execution: read session approval mode: %w", err)
	}
	var sections []string
	if mode == approval.ModePlan {
		sections = append(sections, "## Read-only Plan mode\n\nInvestigate with read-only tools. Writes, commands and network access are blocked. Propose a plan, with set_plan if it is available, and ask for approval with exit_plan_mode before implementing it.")
	}
	if len(steps) > 0 {
		sections = append(sections, "## Current plan\n\n"+planpresentation.Render(steps))
	}
	if len(sections) == 0 {
		return corechat.Message{}, false, nil
	}
	message := runtimeContextMessage(RuntimeContextSessionPlan, strings.Join(sections, "\n\n"))
	return message, true, nil
}
