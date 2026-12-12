package main

import (
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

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
	listSchedulesDescription = "List recurring schedules with their instructions and timing.\n\n" +
		"Use id to run a schedule now. To edit or delete it, also pass its revision as expected_revision. Check next_run_at for the next start and latest_run for the last session. Paused schedules have no next_run_at.\n\n" +
		"Schedules are listed newest first. When next_cursor is not empty, pass it as cursor for the next page."

	createScheduleDescription = "Create a recurring schedule that starts a new agent session with the given instructions.\n\n" +
		"Use it only when the user asks for work to repeat on a schedule, not for the current task, a one-time action or a long-running goal. Each session works alone, so write instructions that make sense without this conversation.\n\n" +
		"The schedule starts enabled. Check next_run_at against the requested local time. Change or pause it with schedules_update. Run it immediately only if the user asks."

	updateScheduleDescription = "Change, pause or resume a recurring schedule when the user asks.\n\n" +
		"Pass id and expected_revision from schedules_list, plus only the fields to change; omitted fields keep their values. Set enabled to false to pause or true to resume.\n\n" +
		"Each run also changes the revision. On a conflict, read the latest schedule and check that the intended change still applies."

	deleteScheduleDescription = "Delete a recurring schedule permanently when the user asks.\n\n" +
		"Pass id and expected_revision from schedules_list. Sessions it already started are kept. To stop a schedule without deleting it, set enabled to false with schedules_update."

	runScheduleDescription = "Start one extra run of an existing schedule now at the user's request.\n\n" +
		"A new session starts with the schedule's current instructions, workspace and model, even if it is paused; its timetable is unchanged. The returned session_id and run_id confirm that the session started. The work may still be running."
)

type createScheduleArgs struct {
	ProjectID       string `json:"project_id,omitempty" jsonschema_description:"Project the sessions start in, as project_id from schedules_list. Omit to start them outside any project."`
	Title           string `json:"title,omitempty" jsonschema_description:"Short label shown in the schedule list. Omit for an untitled schedule."`
	Instructions    string `json:"instructions" jsonschema:"minLength=1" jsonschema_description:"Self-contained task for each new session. Include the desired outcome, relevant paths and any restrictions."`
	CWD             string `json:"cwd,omitempty" jsonschema_description:"Existing working directory for the sessions. Omit for the default workspace."`
	Provider        string `json:"provider,omitempty" jsonschema_description:"Provider ID to use with model. Omit both for the default model unless the user chose one."`
	Model           string `json:"model,omitempty" jsonschema_description:"Model ID to use with provider. Omit both for the default model unless the user chose one."`
	ReasoningEffort string `json:"reasoning_effort,omitempty" jsonschema_description:"Reasoning effort supported by the selected provider and model. Omit for the model default."`
	Cron            string `json:"cron" jsonschema:"minLength=1" jsonschema_description:"Five-field cron expression read in time_zone, such as 0 9 * * 1-5 for 9:00 on weekdays."`
	TimeZone        string `json:"time_zone,omitempty" jsonschema_description:"IANA time zone, such as Asia/Shanghai. Defaults to this computer's time zone."`
}

func buildSchedules(t toolCommands) ([]toolcontract.Tool, error) {
	list, err := pluginsdk.NewTool[wire.ListInput, wire.Page](pluginsdk.ToolConfig{Name: listSchedulesTool, Title: "List schedules", Description: listSchedulesDescription}, t.list)
	if err != nil {
		return nil, err
	}
	create, err := pluginsdk.NewTool[createScheduleArgs, schedule.Snapshot](pluginsdk.ToolConfig{Name: createScheduleTool, Title: "Create a schedule", Description: createScheduleDescription}, t.create)
	if err != nil {
		return nil, err
	}
	update, err := pluginsdk.NewTool[scheduling.UpdateCommand, schedule.Snapshot](pluginsdk.ToolConfig{Name: updateScheduleTool, Title: "Update a schedule", Description: updateScheduleDescription}, t.update)
	if err != nil {
		return nil, err
	}
	deleteSchedule, err := pluginsdk.NewTool[wire.DeleteInput, wire.DeleteResult](pluginsdk.ToolConfig{Name: deleteScheduleTool, Title: "Delete a schedule", Description: deleteScheduleDescription}, t.delete)
	if err != nil {
		return nil, err
	}
	manualRun, err := pluginsdk.NewTool[wire.ItemInput, schedule.RunReference](pluginsdk.ToolConfig{Name: runScheduleTool, Title: "Run a schedule now", Description: runScheduleDescription}, t.run)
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
			return schedule.Draft{}, fmt.Errorf("%s: %w: %w; set time_zone", createScheduleTool, schedule.ErrInvalidTimeZone, err)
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
	if errors.Is(cause, frame.ErrOutcomeUnknown) {
		return err
	}
	if _, receipted := errors.AsType[*frame.Refusal](err); receipted {
		return pluginsdk.DefiniteToolFailure(err)
	}
	return err
}
