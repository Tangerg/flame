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

const (
	listSchedulesTool  = "list"
	createScheduleTool = "create"
	updateScheduleTool = "update"
	deleteScheduleTool = "delete"
	runScheduleTool    = "run"
)

const (
	listSchedulesDescription = "List recurring schedules with their ids, revisions, instructions and timing.\n\n" +
		"Use it to find a schedule's id and revision before schedules_update, schedules_delete or schedules_run. Each schedule shows its cron expression and the time zone it is read in, its workspace and model, when it runs next, and the session its latest run started. A paused schedule has no nextRunAt.\n\n" +
		"Set projectId to list one Project's schedules. Schedules are listed newest first, up to limit per page (default and maximum 100). When nextCursor is not empty, pass it as cursor to get the next page."

	createScheduleDescription = "Create a recurring schedule that starts a new agent session with the given instructions.\n\n" +
		"Use it only when the user asks for work to repeat on a schedule, not for the current task, a one-time future action, or a long-running goal. Each time the cron expression matches, a new session starts and works through the instructions on its own, so write them to make sense without this conversation.\n\n" +
		"The schedule starts enabled. Use schedules_update to change or pause it and schedules_run to try it once now."

	updateScheduleDescription = "Change, pause or resume a recurring schedule when the user asks.\n\n" +
		"Pass the id and expectedRevision from schedules_list, plus only the fields to change; omitted fields keep their values, and an empty title or cwd clears it. Set enabled to false to pause the schedule or true to resume it. To change the model, set modelSelection.provider and modelSelection.model together; set both to empty strings to use the default model.\n\n" +
		"The revision also changes each time the schedule runs. If it changed, list the schedules again before deciding on a new change."

	deleteScheduleDescription = "Delete a recurring schedule permanently, when the user asks.\n\n" +
		"Pass the id and expectedRevision from schedules_list. If the revision changed, list the schedules again before deciding whether to delete it. Sessions the schedule already started are not affected.\n\n" +
		"To stop a schedule without deleting it, use schedules_update with enabled set to false."

	runScheduleDescription = "Run an existing schedule once now, when the user asks.\n\n" +
		"Pass the id from schedules_list. A new session starts with the schedule's current instructions, workspace and model, even if the schedule is paused, and its regular timetable is unchanged.\n\n" +
		"The result gives the new session's sessionId and runId once it has started, not when it finishes."
)

type createScheduleArgs struct {
	ProjectID       string `json:"projectId,omitempty" jsonschema_description:"Project whose sessions the schedule starts, as the projectId shown by schedules_list. Omit to start sessions outside any Project."`
	Title           string `json:"title,omitempty" jsonschema_description:"Short name shown in the schedule list. Omit to leave the schedule untitled."`
	Instructions    string `json:"instructions" jsonschema:"minLength=1" jsonschema_description:"Complete, self-contained instructions for each scheduled session."`
	CWD             string `json:"cwd,omitempty" jsonschema_description:"Existing directory each scheduled session works in. Omit to use the default workspace."`
	Provider        string `json:"provider,omitempty" jsonschema_description:"Model provider id, set together with model. Omit both unless the user chose a model; the default model is then used."`
	Model           string `json:"model,omitempty" jsonschema_description:"Model id, set together with provider. Omit both unless the user chose a model; the default model is then used."`
	ReasoningEffort string `json:"reasoningEffort,omitempty" jsonschema_description:"Reasoning effort supported by the chosen model; requires provider and model. Omit to use the model's default."`
	Cron            string `json:"cron" jsonschema:"minLength=1" jsonschema_description:"Five-field cron expression (minute hour day-of-month month day-of-week) read in timeZone, such as 0 9 * * 1-5 for 9:00 on weekdays."`
	TimeZone        string `json:"timeZone,omitempty" jsonschema_description:"IANA time zone the cron expression is read in, such as Asia/Shanghai. Defaults to this computer's time zone."`
}

func buildSchedules(t toolCommands) ([]toolcontract.Tool, error) {
	list, err := toolcontract.NewFunc[wire.ListInput, wire.Page](toolcontract.FuncConfig{Name: listSchedulesTool, Description: listSchedulesDescription}, t.list)
	if err != nil {
		return nil, err
	}
	create, err := toolcontract.NewFunc[createScheduleArgs, schedule.Snapshot](toolcontract.FuncConfig{Name: createScheduleTool, Description: createScheduleDescription}, t.create)
	if err != nil {
		return nil, err
	}
	update, err := toolcontract.NewFunc[scheduling.UpdateCommand, schedule.Snapshot](toolcontract.FuncConfig{Name: updateScheduleTool, Description: updateScheduleDescription}, t.update)
	if err != nil {
		return nil, err
	}
	deleteSchedule, err := toolcontract.NewFunc[wire.DeleteInput, wire.DeleteResult](toolcontract.FuncConfig{Name: deleteScheduleTool, Description: deleteScheduleDescription}, t.delete)
	if err != nil {
		return nil, err
	}
	manualRun, err := toolcontract.NewFunc[wire.ItemInput, schedule.RunReference](toolcontract.FuncConfig{Name: runScheduleTool, Description: runScheduleDescription}, t.run)
	if err != nil {
		return nil, err
	}
	return []toolcontract.Tool{list, create, update, deleteSchedule, manualRun}, nil
}

func (in createScheduleArgs) draft(hostTimeZone func() (string, error)) (schedule.Draft, error) {
	selection, err := flamemodel.NewWithReasoningEffort(in.Provider, in.Model, in.ReasoningEffort)
	if err != nil {
		return schedule.Draft{}, fmt.Errorf("%s: %w", createScheduleTool, err)
	}
	timeZone := in.TimeZone
	if timeZone == "" {
		if timeZone, err = hostTimeZone(); err != nil {
			return schedule.Draft{}, fmt.Errorf("%s: %w: %w; set timeZone", createScheduleTool, schedule.ErrInvalidTimeZone, err)
		}
	}
	return schedule.Draft{
		Title:          in.Title,
		Instructions:   in.Instructions,
		CWD:            in.CWD,
		ProjectID:      in.ProjectID,
		ModelSelection: selection,
		Cron:           in.Cron,
		TimeZone:       timeZone,
		Enabled:        true,
	}, nil
}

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
