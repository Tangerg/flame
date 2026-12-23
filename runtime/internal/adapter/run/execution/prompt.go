package execution

import (
	"context"
	"crypto/sha256"
	"fmt"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/planpresentation"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	plandomain "github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	corechat "github.com/Tangerg/scope/core/chat"
)

// MemoryTarget is the Memory project target of a Run: its Project when the
// Session has one, otherwise its workspace directory, so directory memories never
// reach a Project implicitly.
func MemoryTarget(project identity.ProjectID, workspaceCWD string) string {
	if !project.IsZero() {
		return project.String()
	}
	return workspaceCWD
}

func (w *WorkingContextComposer) composeSystemMessage(
	ctx context.Context,
	executionCWD string,
	projectID identity.ProjectID,
	pinned MemorySection,
) (*corechat.Message, error) {
	var prompt promptComposition
	if instructions := strings.TrimSpace(w.config.DistributionInstructions); instructions != "" {
		source := fmt.Sprintf("distribution:sha256:%x", sha256.Sum256([]byte(instructions)))
		prompt.append(instructions, contextSourceBasePrompt.source(source))
	}
	prompt.append(environmentPrompt(executionCWD, w.config.Now()), contextSourceEnvironment.source(executionCWD))
	if !projectID.IsZero() {
		current, err := w.config.Projects.Get(ctx, projectID)
		if err != nil {
			return nil, fmt.Errorf("execution: load Project instructions: %w", err)
		}
		if instructions := current.Instructions(); instructions != "" {
			prompt.append(
				"## Project instructions: "+current.Name()+"\n\n"+instructions,
				contextSourceProjectInstructions.source(projectID.String()+"@"+strconv.FormatUint(current.Revision(), 10)),
			)
		}
	}

	if sources := pinned.sources(contextSourcePinnedMemory); len(sources) > 0 {
		prompt.append(pinned.Text, sources[0], sources[1:]...)
	}

	guidance, err := promptsource.AgentDocs{}.Find(ctx, executionCWD, w.config.UserHome)
	if err != nil {
		return nil, fmt.Errorf("execution: load agent documents: %w", err)
	}
	if len(guidance.Files) > 0 {
		sources := make(contextSources, 0, len(guidance.Files))
		for _, file := range guidance.Files {
			sources = append(sources, contextSourceAgentDocument.source(file.Path))
		}
		prompt.append(guidance.Text, sources[0], sources[1:]...)
	}

	if len(prompt.sections) == 0 {
		return nil, nil
	}
	message, err := prompt.systemMessage()
	return &message, err
}

func environmentPrompt(cwd string, now time.Time) string {
	return "## Environment\n\n" +
		"Working directory: " + cwd + "\n" +
		"Platform: " + goruntime.GOOS + "/" + goruntime.GOARCH + "\n" +
		"Today's date: " + now.Format(time.DateOnly) + "\n\n" +
		"Text inside <flame-context> blocks is added by Flame, not written by the user. " +
		"These blocks carry the deferred-tools directory and available skill descriptions, recalled memories, the session's goal and plan, and shells that are still running."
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
