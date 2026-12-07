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

func buildSchedules(t toolCommands) ([]toolcontract.Tool, error) {
	list, err := toolcontract.NewFunc[wire.ListInput, wire.Page](
		toolcontract.FuncConfig{
			Name:        listSchedulesTool,
			Description: "List recurring Agent Run schedules and their ids, revisions, instructions, cron expressions, model choices, and next-run state. Each cron is read in the schedule's time zone. Use projectId to filter, limit to bound the page, and nextCursor to continue. Read the current revision before editing.",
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
	update, err := toolcontract.NewFunc[scheduling.UpdateCommand, schedule.Snapshot](
		toolcontract.FuncConfig{Name: updateScheduleTool, Description: "Edit, pause, or resume a recurring schedule using its id and expectedRevision. Omitted fields keep their values. An empty title or cwd clears it. Set modelSelection.provider and modelSelection.model together to select a model, or clear both to restore Runtime defaults. After a revision conflict, read the schedule again. Use only for changes the user requests."},
		t.update,
	)
	if err != nil {
		return nil, err
	}
	deleteSchedule, err := toolcontract.NewFunc[wire.DeleteInput, wire.DeleteResult](
		toolcontract.FuncConfig{
			Name:        deleteScheduleTool,
			Description: "Permanently delete one recurring Agent Run schedule using its id and expectedRevision when the user requests removal. Captured and accepted work is retained. Use update_schedule to edit or pause a definition.",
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
