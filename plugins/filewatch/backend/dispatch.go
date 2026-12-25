package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const maxRetry = 30 * time.Second

// followRuns wakes dispatch when a Run may have freed the Session that an
// observation continues.
func (w *watcher) followRuns(ctx context.Context) {
	calling, err := w.setup.Background(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "filewatch: start background work", "error", err)
		return
	}
	w.setup.Runtime.WatchRuntimeTopics(calling, []protocol.Topic{{Name: protocol.TopicRuns}}, func(protocol.CatalogEvent) { w.progressed.raise() }, func(err error) {
		slog.WarnContext(ctx, "filewatch: watch the progress of runs", "error", err)
	})
}

// dispatch gives every retained observation its end. Nothing announces what
// else than a Run an observation may wait for, so it is tried again on a clock.
func (w *watcher) dispatch(ctx context.Context) {
	attempts := 0
	for {
		var retry <-chan time.Time
		if w.startPending(ctx) {
			attempts = 0
		} else {
			retry = time.After(min(time.Second<<min(attempts, 5), maxRetry))
			attempts++
		}
		select {
		case <-ctx.Done():
			return
		case <-w.captured:
		case <-w.progressed:
		case <-retry:
		}
	}
}

// startPending gives every pending observation one attempt and reports whether
// all of them have ended.
func (w *watcher) startPending(ctx context.Context) (settled bool) {
	observations, reason := w.store.pending(ctx)
	settled = reason == nil
	for _, observation := range observations {
		ended, err := w.attempt(ctx, observation)
		if ctx.Err() != nil {
			return false
		}
		if err == nil {
			err = w.store.end(ctx, ended)
		}
		if err == nil {
			w.announce(ctx)
			continue
		}
		settled = false
		if reason == nil && !occupied(err) {
			reason = err
		}
	}
	w.report(ctx, func(status *filewatch.Status) {
		status.DispatchError = ""
		if reason != nil {
			status.DispatchError = reason.Error()
		}
	})
	return settled
}

// attempt asks Runtime for the observation's Run. Every attempt has the same
// key, so a lost answer is found again instead of starting a second Run.
func (w *watcher) attempt(ctx context.Context, observation filewatch.Observation) (filewatch.Observation, error) {
	calling, err := framecall.WithInvocation(ctx, observation.Event().Capture.Invocation)
	if err != nil {
		return observation, err
	}
	options := protocol.CommandOptions{IdempotencyKey: identity.DigestStrings("filewatch-observation", observation.ID()).String(), IdempotencyNamespace: w.scope}
	destination, err := w.setup.Runtime.StartCaptured(calling, options, func() (protocol.StartRunRequest, error) {
		return w.opening(calling, observation)
	})
	if err == nil {
		return observation.Start(filewatch.Destination(destination))
	}
	if refusal := finalRefusal(err); refusal != nil {
		return observation.Refuse(refusal)
	}
	return observation, err
}

// finalRefusal is why an observation will never start. After any other error it
// waits for its next attempt.
func finalRefusal(err error) *frame.Refusal {
	if refusal, refused := frame.RefusalOf(err); refused {
		return refusal
	}
	problem, refused := protocol.RefusalOf(err)
	if !refused || problem.Recovery == protocol.RecoverWait || occupied(err) {
		return nil
	}
	return &frame.Refusal{Code: problem.Code, Message: problem.Message}
}

// occupied reports that the target Session is at work, or went on while the
// start was being prepared.
func occupied(err error) bool {
	return errors.Is(err, protocol.ErrSessionBusy) || errors.Is(err, protocol.ErrConditionStale) || errors.Is(err, protocol.ErrHistoryChanged)
}

func (w *watcher) opening(ctx context.Context, observation filewatch.Observation) (start protocol.StartRunRequest, err error) {
	trigger := observation.Event().Capture.Trigger
	input, err := observation.Input()
	if err != nil {
		return start, err
	}
	start.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: input}}
	if trigger.ProjectID != "" {
		// An installation has one rule, and each observation of it is one version.
		start.Trigger = &protocol.Trigger{Title: trigger.Title, TriggerRef: protocol.TriggerRef{Source: w.source, ProjectID: trigger.ProjectID, Event: "filewatch", OccurrenceID: "rule", OccurrenceVersion: observation.ID()}}
	}
	if trigger.TargetSessionID == "" {
		start.Target = protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: trigger.Title, ProjectID: trigger.ProjectID, WorkspaceID: trigger.WorkspaceID}}}
		start.Options = &protocol.RunOptions{Model: &protocol.SessionModel{Provider: trigger.Provider, Model: trigger.Model, ReasoningEffort: trigger.ReasoningEffort}}
		return start, nil
	}
	target, err := w.target(ctx, trigger)
	if err != nil {
		return start, err
	}
	action := target.Current.Start
	if !action.Allowed || action.Condition == nil {
		return start, protocol.ErrSessionBusy
	}
	start.Target = protocol.StartTarget{Kind: protocol.StartExisting, SessionID: target.ID, HistoryID: target.HistoryID, Condition: action.Condition.Token}
	return start, nil
}

// target reads the Session that the rule continues, which has to stay where the
// person chose it.
func (w *watcher) target(ctx context.Context, trigger filewatch.Draft) (*protocol.SessionInfo, error) {
	session, err := w.setup.Runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: trigger.TargetSessionID})
	if err != nil {
		return nil, err
	}
	if session.WorkspaceID != trigger.WorkspaceID {
		return nil, &frame.Refusal{Code: "target_workspace", Message: "the target session works in another folder now"}
	}
	if trigger.ProjectID != "" && session.ProjectID != trigger.ProjectID {
		return nil, &frame.Refusal{Code: "target_project", Message: "the target session belongs to another project now"}
	}
	return session, nil
}
