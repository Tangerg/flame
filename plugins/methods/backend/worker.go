package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"time"

	"github.com/Tangerg/flame/plugins/methods/internal/contract"
	"github.com/Tangerg/flame/plugins/methods/internal/wire"
	"github.com/Tangerg/flame/sdk/go/background"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type connector struct {
	store store
	wake  chan struct{}
}

func (c *connector) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *connector) setup(ctx context.Context, setup pluginmcp.Setup) (io.Closer, error) {
	for _, entry := range setup.Contributions() {
		if entry.Export != contract.Export || entry.Background == nil {
			continue
		}
		host, err := hostClient(ctx)
		if err != nil {
			return nil, err
		}
		worker, err := pluginmcp.NewBackground(ctx, pluginmcp.BackgroundConfig{
			Run:     func(ctx context.Context) { c.runWorker(ctx, host, entry.ID) },
			Release: host.Close,
		})
		if err != nil {
			return nil, errors.Join(err, host.Close())
		}
		return worker, nil
	}
	return nil, nil
}

// Runs advance on Runtime change notices and on their own progress, since an
// advanced record may be ready for its next step at once. Only a failed
// observation is retried on a clock: nothing announces that its cause cleared.
func (c *connector) runWorker(ctx context.Context, host *runtimeclient.Client, contribution string) {
	changed := make(chan struct{}, 1)
	signal := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	go host.WatchRuntimeTopics(ctx, []protocol.RuntimeTopic{protocol.TopicRunsChanged, protocol.TopicProjectsChanged}, func(protocol.RuntimeEvent) { signal() }, func(err error) {
		slog.WarnContext(ctx, "methods: watch Runtime changes", "error", err)
	})
	dirty := true
	failures := 0
	var retry <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-c.wake:
			dirty = true
		case <-retry:
		}
		advanced, failed := c.advanceAll(ctx, host)
		if advanced || dirty {
			if err := host.NotifyPluginChange(ctx, protocol.PluginChangeNotice{Contribution: contribution}, protocol.CallOptions{}); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "methods: notify project", "error", err)
			}
		}
		dirty, retry = false, nil
		if advanced {
			signal()
		}
		if failed {
			retry = time.After(min(time.Second<<min(failures, 5), 30*time.Second))
			failures++
		} else {
			failures = 0
		}
	}
}

func (c *connector) advanceAll(ctx context.Context, host *runtimeclient.Client) (changed, failed bool) {
	works, err := c.store.pendingExecutions(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "methods: read pending executions", "error", err)
		}
		return false, true
	}
	for _, original := range works {
		work := original
		if err := c.advance(ctx, host, &work); err != nil {
			if ctx.Err() != nil {
				return changed, false
			}
			switch {
			case errors.Is(err, protocol.ErrSessionBusy):
				work.Reason = "Project admission is paused or a Run is using the worktree."
				failed = true
			case errors.Is(err, protocol.ErrIdempotencyStoreMismatch):
				work.State, work.Reason = wire.Blocked, "The original Runtime authority is unavailable."
			default:
				if refusal, known := errors.AsType[rejection](err); known {
					work.State, work.Reason = wire.Blocked, string(refusal)
				} else {
					slog.WarnContext(ctx, "methods: observe execution", "execution", work.ID, "error", err)
					work.Reason = "Waiting to confirm the original Run or evidence."
					failed = true
				}
			}
		}
		if ctx.Err() != nil {
			return changed, false
		}
		if !reflect.DeepEqual(work, original) {
			if err := c.store.update(ctx, work); err != nil {
				slog.WarnContext(ctx, "methods: retain execution", "execution", work.ID, "error", err)
				failed = true
			} else {
				changed = true
			}
		}
	}
	return changed, failed
}

func (c *connector) advance(ctx context.Context, host *runtimeclient.Client, work *record) error {
	switch work.State {
	case wire.Queued:
		run, err := startMethodRun(ctx, host, *work, changeStage)
		if err != nil {
			return err
		}
		work.Change, work.State, work.Reason = run, wire.Changing, ""
	case wire.Changing:
		current, err := readMethodRun(ctx, host, work.Change)
		if err != nil {
			return err
		}
		done, err := methodRunCompleted(current)
		if err != nil || !done {
			return err
		}
		preview, err := currentWorktree(ctx, host, *work)
		if err != nil {
			return err
		}
		work.Handoff, work.Patch = preview.Digest, preview.Patch
		work.State, work.Reason = wire.Reviewing, ""
	case wire.Reviewing:
		return advanceReview(ctx, host, work)
	}
	return nil
}

type runStage string

const (
	changeStage runStage = "method-change"
	reviewStage runStage = "method-review"
)

func startMethodRun(ctx context.Context, host *runtimeclient.Client, work record, stage runStage) (*wire.Run, error) {
	stageName := string(stage)
	review := stage == reviewStage
	body := "Make the requested changes in this managed worktree. Apply edits in this workspace and report the results.\n\n" + work.Version.Change + "\n\nOriginal worktree handoff: " + work.Before
	meta := protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
		InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion, protocol.InterruptApproval},
	}}
	restrictions := &background.Restrictions{
		Tools: []background.ToolAccess{background.AskUser}, ExactModel: true, DirectChildren: review,
	}
	if review {
		assignments, err := json.Marshal(methodAssignments(work))
		if err != nil {
			return nil, err
		}
		body = "Delegate both checks in the same turn. Pass through each summary and instructions exactly. Wait for both original results, then summarize.\n\n" + string(assignments)
		meta.ClientCapabilities.Features = map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}}
	} else {
		restrictions.Tools = append(restrictions.Tools, background.EditWorkspace, background.Plan)
	}
	entropy, err := methodDigest([2]string{work.ID, stageName})
	if err != nil {
		return nil, err
	}
	session, sessionErr := identity.NewSession(entropy)
	run, runErr := identity.NewRun(entropy)
	if err := errors.Join(sessionErr, runErr); err != nil {
		return nil, err
	}
	request := protocol.StartRunRequest{
		NewSession: &protocol.RunSessionOpening{
			SessionID: session.String(), RunID: run.String(), Title: stageName + " " + work.Version.Title,
			ProjectID: work.ProjectID, Workspace: &protocol.WorkspaceRef{Path: work.Workspace},
		},
		Provider: work.Version.Provider, Model: work.Version.Model,
		Background: &protocol.BackgroundTrigger{
			BackgroundEvent: protocol.BackgroundEvent{ProjectID: work.ProjectID, Name: stageName, ID: work.ID, Version: work.Version.ID, Title: work.Version.Title},
			Restrictions:    restrictions,
		},
		Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: body}},
	}
	expected := &wire.Run{ID: run.String(), SessionID: session.String()}
	key := stageName + ":" + work.ID
	acceptance, err := host.GetRunAcceptance(ctx, protocol.GetRunAcceptanceRequest{
		Namespace: work.Namespace, Key: key, Operation: protocol.RunCommandStart, Request: &request,
	}, protocol.CallOptions{RequestMeta: meta})
	if err != nil {
		return nil, err
	}
	switch acceptance.Type {
	case protocol.RunAcceptanceAccepted:
		if acceptance.RunID != expected.ID || acceptance.SessionID != expected.SessionID {
			return nil, protocol.ErrInvalidResponse
		}
		return expected, nil
	case protocol.RunAcceptanceRetired:
		return nil, refuse("the original method Run was retired")
	case protocol.RunAcceptanceNotRecorded:
		if !review {
			preview, err := currentWorktree(ctx, host, work)
			if err != nil {
				return nil, err
			}
			if work.Before != preview.Digest {
				return nil, refuse("the worktree changed before the method began")
			}
		}
	default:
		return nil, protocol.ErrInvalidResponse
	}
	observation, cancel := context.WithCancel(ctx)
	defer cancel()
	reply, _, err := host.StartRun(observation, request, protocol.CommandOptions{
		IdempotencyKey: key, IdempotencyNamespace: work.Namespace, RequestMeta: meta,
	})
	if err != nil {
		return nil, err
	}
	if reply.RunID != expected.ID {
		return nil, protocol.ErrInvalidResponse
	}
	return expected, nil
}

func readMethodRun(ctx context.Context, host *runtimeclient.Client, run *wire.Run) (*protocol.RunRef, error) {
	current, err := host.GetRun(ctx, protocol.GetRunRequest{RunID: run.ID}, protocol.CallOptions{})
	if errors.Is(err, protocol.ErrRunNotFound) {
		return nil, refuse("the original method Run is unavailable")
	}
	if err != nil {
		return nil, err
	}
	if current.ID != run.ID || current.SessionID != run.SessionID {
		return nil, protocol.ErrInvalidResponse
	}
	return current, nil
}

func methodRunCompleted(current *protocol.RunRef) (bool, error) {
	if current.Status != protocol.RunStatusFinished {
		return false, nil
	}
	if current.Outcome == nil || current.Outcome.Type != runoutcome.Completed {
		return false, refuse("the original method Run did not complete")
	}
	return true, nil
}
