package persistence

import (
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	"github.com/Tangerg/scope/core/chat"
)

var stagedFork = sqljson.New[forkHistory]("history")

type forkHistory struct {
	Origin         sessions.ForkOrigin
	Inputs         []sessions.InputRecord
	Child          forkChild
	Messages       []chat.Message
	Runs           []forkRun
	Items          []storedTranscriptRow
	ToolResults    []transcript.ToolResultBlob
	PlanBoundaries []sessions.RunPlanBoundary
	InitialPlan    *plan.Snapshot `json:",omitzero"`
}

type forkRun struct {
	Run   runRow
	Usage runUsageRow
}

type forkChild struct {
	ID        identity.SessionID
	ParentID  identity.SessionID
	Project   identity.ProjectID
	Title     string
	Defaults  session.Defaults
	CreatedAt time.Time
	UpdatedAt time.Time
	Isolated  bool
	Revision  uint64
}

func newForkHistory(fork sessions.ForkPlan) (forkHistory, error) {
	history := fork.History()
	child := history.Session.Snapshot()
	staged := forkHistory{Origin: fork.Origin(), Inputs: history.Inputs,
		Child: forkChild{
			ID: child.ID, ParentID: child.ParentID, Project: child.Project, Title: child.Title,
			Defaults: child.Defaults, CreatedAt: child.CreatedAt, UpdatedAt: child.UpdatedAt,
			Isolated: child.Isolated, Revision: child.Revision,
		},
		Messages: history.Messages, ToolResults: history.ToolResults, PlanBoundaries: fork.PlanBoundaries(),
	}
	for _, value := range history.Runs {
		stored, err := newTerminalRunRow(value.Run)
		if err != nil {
			return forkHistory{}, err
		}
		staged.Runs = append(staged.Runs, forkRun{Run: stored, Usage: newRunUsageRow(value.Usage)})
	}
	for _, item := range history.Items {
		stored, err := newStoredTranscriptRow(item)
		if err != nil {
			return forkHistory{}, err
		}
		staged.Items = append(staged.Items, stored)
	}
	if replacement := fork.PlanReplacement(); replacement != nil {
		staged.InitialPlan = new(replacement.State().Snapshot())
	}
	return staged, nil
}

func (f forkHistory) restore(workspace session.Workspace) (sessions.HistorySnapshot, *plan.Replacement, error) {
	child, err := session.Restore(session.Snapshot{
		ID: f.Child.ID, ParentID: f.Child.ParentID, Project: f.Child.Project, Title: f.Child.Title,
		Workspace: workspace, Defaults: f.Child.Defaults, Isolated: f.Child.Isolated,
		CreatedAt: f.Child.CreatedAt, UpdatedAt: f.Child.UpdatedAt, Revision: f.Child.Revision,
	})
	if err != nil {
		return sessions.HistorySnapshot{}, nil, err
	}
	history := sessions.HistorySnapshot{Session: child, Inputs: f.Inputs, Messages: f.Messages, ToolResults: f.ToolResults}
	for _, stored := range f.Runs {
		snapshot, err := stored.Run.snapshot()
		if err != nil {
			return sessions.HistorySnapshot{}, nil, err
		}
		value, err := run.Restore(snapshot)
		if err != nil {
			return sessions.HistorySnapshot{}, nil, err
		}
		usage, err := stored.Usage.usage()
		if err != nil {
			return sessions.HistorySnapshot{}, nil, err
		}
		history.Runs = append(history.Runs, sessions.HistoryRun{Run: value, Usage: usage})
	}
	inputs := make(map[identity.ItemID]*sessions.InputRecord, len(f.Inputs))
	for index := range f.Inputs {
		input := &f.Inputs[index]
		inputs[input.ItemID] = input
	}
	for _, item := range f.Items {
		if input := inputs[item.ItemID]; input != nil && input.RootRunID == item.RunID {
			item.inputOrigin, item.inputBlocks = input.Body.Origin, &input.Body.Content
		}
		value, err := item.restore()
		if err != nil {
			return sessions.HistorySnapshot{}, nil, err
		}
		history.Items = append(history.Items, value)
	}
	if err := history.ValidateToolResults(); err != nil {
		return sessions.HistorySnapshot{}, nil, err
	}
	if f.InitialPlan == nil {
		return history, nil, nil
	}
	state, err := plan.Restore(*f.InitialPlan)
	if err != nil {
		return sessions.HistorySnapshot{}, nil, err
	}
	replacement, err := plan.NewReplacement(plan.Current{}.Version(), state)
	return history, &replacement, err
}
