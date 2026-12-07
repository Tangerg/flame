package main

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	framecall "github.com/Tangerg/frame/sdk/go/call"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

type createScheduleArgs struct {
	ProjectID       string `json:"project_id,omitempty"`
	Title           string `json:"title,omitempty" jsonschema_description:"Optional concise name for this recurring automation."`
	Instructions    string `json:"instructions" jsonschema:"minLength=1" jsonschema_description:"Complete self-contained instructions for each scheduled Agent Run."`
	WorkspacePath   string `json:"workspace_path,omitempty" jsonschema_description:"Workspace path for each scheduled Run. Omit to use the configured default workspace."`
	Provider        string `json:"provider,omitempty" jsonschema_description:"Model provider id. Set together with model only when the user explicitly chose both; otherwise omit both."`
	Model           string `json:"model,omitempty" jsonschema_description:"Model id. Set together with provider only when the user explicitly chose both; otherwise omit both."`
	ReasoningEffort string `json:"reasoning_effort,omitempty" jsonschema_description:"Optional reasoning intensity supported by the selected model. Omit to use the provider default."`
	Cron            string `json:"cron" jsonschema:"minLength=1" jsonschema_description:"Five-field cron (minute hour day-of-month month day-of-week) read in time_zone, for example 0 9 * * *."`
	TimeZone        string `json:"time_zone,omitempty" jsonschema_description:"IANA time zone the cron is read in, for example Asia/Shanghai. Omit to use the user's local time zone."`
}

type updateScheduleArgs struct {
	ProjectID        *string `json:"project_id,omitzero"`
	ScheduleID       string  `json:"schedule_id" jsonschema:"minLength=1"`
	ExpectedRevision uint64  `json:"expected_revision" jsonschema:"minimum=1" jsonschema_description:"The revision returned by list_schedules, create_schedule or update_schedule. Refresh after a revision conflict."`
	Title            *string `json:"title,omitzero"`
	Instructions     *string `json:"instructions,omitzero"`
	WorkspacePath    *string `json:"workspace_path,omitzero"`
	Provider         *string `json:"provider,omitzero" jsonschema_description:"Set with model only when the user chooses an exact pair; set both to empty strings to restore Runtime defaults."`
	Model            *string `json:"model,omitzero"`
	ReasoningEffort  *string `json:"reasoning_effort,omitzero"`
	Cron             *string `json:"cron,omitzero" jsonschema_description:"Five-field cron read in the schedule's time zone."`
	TimeZone         *string `json:"time_zone,omitzero" jsonschema_description:"IANA time zone the cron is read in."`
	Enabled          *bool   `json:"enabled,omitzero" jsonschema_description:"False pauses future cron occurrences; already captured or accepted work is retained."`
}

type deleteScheduleArgs struct {
	ScheduleID       string `json:"schedule_id" jsonschema:"minLength=1" jsonschema_description:"Exact schedule id from the inspected definition."`
	ExpectedRevision uint64 `json:"expected_revision" jsonschema:"minimum=1" jsonschema_description:"Revision of the inspected definition. Review the current schedule again after a revision conflict."`
}

type listScheduleArgs struct {
	Cursor string `json:"cursor,omitempty" jsonschema_description:"Opaque continuation returned by a previous list_schedules call. Omit for the first page."`
}

func buildSchedules(t toolCommands) ([]toolcontract.Tool, error) {
	list, err := toolcontract.NewFunc[listScheduleArgs, wire.Page](
		toolcontract.FuncConfig{
			Name:        listSchedulesTool,
			Description: "List recurring Agent Run schedules and their ids, revisions, instructions, cron expressions, model choices, and next-run state. Each cron is read in the schedule's time zone. Read the current revision before editing.",
		},
		t.list,
	)
	if err != nil {
		return nil, err
	}
	create, err := toolcontract.NewFunc[createScheduleArgs, schedule.Snapshot](
		toolcontract.FuncConfig{
			Name: createScheduleTool,
			Description: "Create an enabled recurring schedule that starts a new Agent Run from self-contained instructions at each five-field cron occurrence. " +
				"Use only when the user explicitly asks for recurring automated work; do not use for the current request, a one-off future action, or an autonomous Goal.",
		},
		t.create,
	)
	if err != nil {
		return nil, err
	}
	update, err := toolcontract.NewFunc[updateScheduleArgs, schedule.Snapshot](
		toolcontract.FuncConfig{Name: updateScheduleTool, Description: "Edit or pause/resume an existing recurring schedule using its observed revision. Omitted fields stay unchanged; supplied empty title/workspace clears them. Retains the schedule identity and captured work. Use only for changes the user requests."},
		t.update,
	)
	if err != nil {
		return nil, err
	}
	deleteSchedule, err := toolcontract.NewFunc[deleteScheduleArgs, wire.DeleteResult](
		toolcontract.FuncConfig{
			Name:        deleteScheduleTool,
			Description: "Permanently delete one recurring Agent Run schedule at its inspected revision when the user requests removal. Captured and accepted work is retained. Use update_schedule to edit or pause a definition.",
		},
		t.delete,
	)
	if err != nil {
		return nil, err
	}
	manualRun, err := toolcontract.NewFunc[wire.ItemInput, scheduling.RunReference](
		toolcontract.FuncConfig{Name: runScheduleTool, Description: "Immediately run an existing schedule once, only when the user asks. Use the id from list_schedules. Captures its current definition through the same durable manual Run operation; returned sessionId and runId identify accepted work, not completed execution."},
		t.run,
	)
	if err != nil {
		return nil, err
	}
	return []toolcontract.Tool{list, create, update, deleteSchedule, manualRun}, nil
}

func (in createScheduleArgs) draft(hostTimeZone func() (string, error)) (schedule.Draft, error) {
	selection, err := flamemodel.NewWithReasoningEffort(in.Provider, in.Model, in.ReasoningEffort)
	if err != nil {
		return schedule.Draft{}, fmt.Errorf("create_schedule: %w", err)
	}
	timeZone := in.TimeZone
	if timeZone == "" {
		if timeZone, err = hostTimeZone(); err != nil {
			return schedule.Draft{}, fmt.Errorf("create_schedule: %w: %w; set time_zone", schedule.ErrInvalidTimeZone, err)
		}
	}
	return schedule.Draft{
		Title:          in.Title,
		Instructions:   in.Instructions,
		CWD:            in.WorkspacePath,
		ProjectID:      in.ProjectID,
		ModelSelection: selection,
		Cron:           in.Cron,
		TimeZone:       timeZone,
		Enabled:        true,
	}, nil
}

func (in updateScheduleArgs) command() scheduling.UpdateCommand {
	return scheduling.UpdateCommand{
		ID: in.ScheduleID, ExpectedRevision: in.ExpectedRevision,
		Patch: schedule.Patch{
			ProjectID: in.ProjectID, Title: in.Title, Instructions: in.Instructions, CWD: in.WorkspacePath,
			Cron: in.Cron, TimeZone: in.TimeZone, Enabled: in.Enabled,
			ModelSelection: flamemodel.Patch{Provider: in.Provider, Model: in.Model, ReasoningEffort: in.ReasoningEffort},
		},
	}
}

const (
	listSchedulesTool  = "list_schedules"
	createScheduleTool = "create_schedule"
	updateScheduleTool = "update_schedule"
	deleteScheduleTool = "delete_schedule"
	runScheduleTool    = "run_schedule"
)

func commandFailure(name string, cause error) error {
	if cause == nil {
		return nil
	}
	err := fmt.Errorf("%s: %w", name, cause)
	if errors.Is(cause, pluginmcp.ErrOutcomeUnconfirmed) {
		return err
	}
	if _, receipted := errors.AsType[*framecall.Refusal](err); receipted {
		return pluginsdk.DefiniteToolFailure(err)
	}
	return err
}
