package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/timezone"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	listSchedulesTool  = "schedules_list"
	createScheduleTool = "schedules_create"
	updateScheduleTool = "schedules_update"
	deleteScheduleTool = "schedules_delete"
	runScheduleTool    = "schedules_run"
)

const (
	listSchedulesDescription = "List scheduled tasks with their instructions, timing and next run.\n\n" +
		"Use id to run a schedule now. To edit or delete it, also pass its revision as expected_revision. Check next_run_at for the next start and latest_run for the last session. Paused schedules have no next_run_at. latest_refusal says why the newest run did not start.\n\n" +
		"Schedules are listed newest first. When next_cursor is not empty, pass it as cursor for the next page."

	createScheduleDescription = "Schedule a recurring task that starts a new agent session on each run.\n\n" +
		"Use it only when the user asks for work to repeat on a schedule, not for the current task, a one-time action or a long-running goal. Each session works alone, so write instructions that make sense without this conversation.\n\n" +
		"The schedule starts enabled. Check next_run_at against the requested local time. Change or pause it with schedules_update. Run it immediately only if the user asks."

	updateScheduleDescription = "Change, pause or resume a recurring schedule when the user asks.\n\n" +
		"Pass id and expected_revision from schedules_list, plus only the fields to change; omitted fields keep their values. Set enabled to false to pause or true to resume.\n\n" +
		"On a conflict, read the latest schedule and check that the intended change still applies."

	deleteScheduleDescription = "Delete a recurring schedule permanently when the user asks.\n\n" +
		"Pass id and expected_revision from schedules_list. Sessions it already started are kept. To stop a schedule without deleting it, set enabled to false with schedules_update."

	runScheduleDescription = "Start one extra run of an existing schedule now at the user's request.\n\n" +
		"A new session starts with the schedule's current instructions, workspace and model, even if it is paused; its timetable is unchanged. The returned session_id and run_id confirm that the session started. The work may still be running."
)

type createScheduleArgs struct {
	ProjectID       string            `json:"project_id,omitempty" jsonschema_description:"Project the sessions start in, as project_id from schedules_list. Omit to start them outside any project."`
	Title           string            `json:"title,omitempty" jsonschema_description:"Short label shown in the schedule list. Omit for an untitled schedule."`
	Instructions    string            `json:"instructions" jsonschema:"minLength=1" jsonschema_description:"Self-contained task for each new session. Include the desired outcome, relevant paths and any restrictions."`
	Locator         *protocol.Locator `json:"locator,omitzero" jsonschema_description:"Workspace for each new session. Use kind root with root_id from workspace_id or hostPath with an absolute path. Omit for the default workspace."`
	Provider        string            `json:"provider,omitempty" jsonschema_description:"Provider ID to use with model. Omit both for the default model unless the user chose one."`
	Model           string            `json:"model,omitempty" jsonschema_description:"Model ID to use with provider. Omit both for the default model unless the user chose one."`
	ReasoningEffort string            `json:"reasoning_effort,omitempty" jsonschema_description:"Reasoning effort supported by the selected provider and model. Omit for the model default."`
	Cron            string            `json:"cron" jsonschema:"minLength=1" jsonschema_description:"Five-field cron expression read in time_zone, such as 0 9 * * 1-5 for 9:00 on weekdays."`
	TimeZone        string            `json:"time_zone,omitempty" jsonschema_description:"IANA time zone, such as Asia/Shanghai. Defaults to this computer's time zone."`
}

func modelTools(schedules definitions, firings *runs) ([]pluginsdk.Tool, error) {
	list, listErr := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: listSchedulesTool, Title: "List schedules", Description: listSchedulesDescription}, schedules.list)
	create, createErr := pluginsdk.NewCommandTool(pluginsdk.ToolConfig{Name: createScheduleTool, Title: "Create a schedule", Description: createScheduleDescription}, pluginsdk.ToolCommand[createScheduleArgs, schedule.Snapshot]{
		Method: wire.Create,
		Execute: func(ctx context.Context, command frame.Invocation, input createScheduleArgs) (schedule.Snapshot, error) {
			draft, err := input.draft(timezone.Host)
			if err != nil {
				return schedule.Snapshot{}, pluginsdk.Refuse(err, classify)
			}
			locator := protocol.Locator{Kind: protocol.LocatorDefault}
			if input.Locator != nil {
				locator = *input.Locator
			}
			return schedules.create(ctx, command, wire.CreateInput{Draft: draft, Locator: locator})
		},
	})
	update, updateErr := pluginsdk.NewCommandTool(pluginsdk.ToolConfig{Name: updateScheduleTool, Title: "Update a schedule", Description: updateScheduleDescription}, pluginsdk.ToolCommand[wire.UpdateInput, schedule.Snapshot]{
		Method: wire.Update, Execute: schedules.update,
	})
	remove, removeErr := pluginstorage.CommandTool(schedules.db, pluginsdk.ToolConfig{Name: deleteScheduleTool, Title: "Delete a schedule", Description: deleteScheduleDescription}, wire.Delete, classify, schedules.remove)
	run, runErr := pluginsdk.NewCommandTool(pluginsdk.ToolConfig{Name: runScheduleTool, Title: "Run a schedule now", Description: runScheduleDescription}, pluginsdk.ToolCommand[wire.ItemInput, schedule.RunReference]{
		Method: wire.RunNow, Execute: firings.request,
	})
	return []pluginsdk.Tool{list, create, update, remove, run}, errors.Join(listErr, createErr, updateErr, removeErr, runErr)
}

func (a createScheduleArgs) draft(hostTimeZone func() (string, error)) (schedule.Draft, error) {
	selection, err := flamemodel.NewWithReasoningEffort(a.Provider, a.Model, a.ReasoningEffort)
	if err != nil {
		return schedule.Draft{}, fmt.Errorf("%s: %w", createScheduleTool, err)
	}
	timeZone := a.TimeZone
	if timeZone == "" {
		if timeZone, err = hostTimeZone(); err != nil {
			return schedule.Draft{}, fmt.Errorf("%s: %w; set time_zone", createScheduleTool, schedule.ErrInvalidTimeZone.Wrap(err))
		}
	}
	return schedule.Draft{
		Title:          a.Title,
		Instructions:   a.Instructions,
		ProjectID:      a.ProjectID,
		ModelSelection: selection,
		Cron:           a.Cron,
		TimeZone:       timeZone,
		Enabled:        true,
	}, nil
}
