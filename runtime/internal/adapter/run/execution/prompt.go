package execution

import (
	"context"
	"fmt"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/planpresentation"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/identity"

	corechat "github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

func (w *WorkingContextComposer) instructions(ctx context.Context, scope runs.ExecutionScope, contributed []PluginContext) (string, error) {
	sections := []string{strings.TrimSpace(w.config.DistributionInstructions), environmentPrompt(scope.Directory().Path(), w.config.Now())}
	if !scope.Project.IsZero() {
		current, err := w.config.Projects.Get(ctx, scope.Project)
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
	return strings.Join(lo.Compact(sections), "\n\n"), nil
}

func environmentPrompt(cwd string, now time.Time) string {
	return "## Environment\n\n" +
		"Working directory: " + cwd + "\n" +
		"Platform: " + goruntime.GOOS + "/" + goruntime.GOARCH + "\n" +
		"Today's date: " + now.Format(time.DateOnly) + "\n\n" +
		"Text inside <flame-context> blocks is added by Flame, not written by the user. " +
		"These blocks carry the deferred-tools directory and available skill descriptions, reference text from installed plugins, the session's goal and plan, and shells with retained output."
}

func (w *WorkingContextComposer) currentSessionState(ctx context.Context, sessionID identity.SessionID) ([]corechat.Message, error) {
	var messages []corechat.Message
	current, found, err := w.config.Goal.Current(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("execution: load current Session Goal: %w", err)
	}
	if found {
		body := "## Autonomous goal\n\nStatus: " + string(current.Status()) + "\nObjective:\n" + current.Objective()
		messages = append(messages, runtimeContextMessage(RuntimeContextSessionGoal, body))
	}
	plan, found, err := w.currentSessionPlan(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if found {
		messages = append(messages, plan)
	}
	if shells := w.config.Shells.RetainedForSession(sessionID.String()); len(shells) > 0 {
		var logs strings.Builder
		logs.WriteString("These commands still have output available:")
		for _, sh := range shells {
			fmt.Fprintf(&logs, "\n- %s: %s", sh.ID, sh.Title)
		}
		logs.WriteString("\n\nUse read_shell_output to read a log, stop_shell to stop a running command, and release_shell to release a finished one.")
		messages = append(messages, runtimeContextMessage(RuntimeContextRetainedShells, logs.String()))
	}
	return messages, nil
}

func (w *WorkingContextComposer) currentSessionPlan(ctx context.Context, sessionID identity.SessionID) (corechat.Message, bool, error) {
	steps, listErr := w.config.Plan.List(ctx, sessionID)
	if listErr != nil {
		return corechat.Message{}, false, fmt.Errorf("execution: load current Session Plan: %w", listErr)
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
