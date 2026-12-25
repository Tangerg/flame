package main

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"errors"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"golang.org/x/sync/singleflight"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// runs carries every firing to its end, whoever asked for it. One firing always
// starts under the same key, so Runtime answers a repeated attempt with the Run
// that it already started.
type runs struct {
	db       framesqlite.Database
	store    *sqlite.ScheduleStore
	setup    backend.Setup
	source   protocol.Source
	scope    string
	attempts singleflight.Group
}

// connect binds the private database to the Runtime store that ctx's call
// reaches. The backend serves no call before that.
func (r *runs) connect(ctx context.Context) error {
	discovery, err := r.setup.Runtime.Discover(ctx)
	if err != nil {
		return err
	}
	r.scope = discovery.Scope
	return pluginstorage.BindRuntimeTarget(ctx, r.db, discovery.Store)
}

func (r *runs) request(ctx context.Context, command frame.Invocation, input wire.ItemInput) (schedule.RunReference, error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || r.setup.Runtime == nil {
		return schedule.RunReference{}, errors.New("schedules: a requested run needs a connected caller")
	}
	return pluginstorage.Once(ctx, r.db, command, func(ctx context.Context) (schedule.RunReference, error) {
		if err := r.db.RunInTx(ctx, func(ctx context.Context) error {
			original, repeated, err := r.store.Firing(ctx, command.CommandID())
			if repeated && original.ScheduleID() != input.ID {
				return frame.ErrConflict
			}
			if err != nil || repeated {
				return err
			}
			scheduled, err := r.store.Get(ctx, input.ID)
			if err != nil {
				return err
			}
			firing, err := scheduled.Request(command.CommandID(), time.Now(), invocation)
			if err != nil {
				return err
			}
			return r.store.Capture(ctx, firing)
		}); err != nil {
			return schedule.RunReference{}, pluginsdk.Refuse(err, classify)
		}
		// The worker would start a captured run anyway, so its caller can no longer
		// take it back.
		firing, err := r.start(context.WithoutCancel(ctx), command.CommandID())
		if err != nil {
			return schedule.RunReference{}, err
		}
		return firing.Result()
	})
}

// receipts states the end of a requested run from its firing. While the worker
// still has to start it, nobody can state one.
type receipts struct {
	pluginstorage.ReceiptStore
	firings *sqlite.ScheduleStore
}

func (r receipts) Read(ctx context.Context, request pluginsdk.ReceiptRequest) (jsontext.Value, bool, error) {
	if request.Method != wire.RunNow {
		return r.ReceiptStore.Read(ctx, request)
	}
	firing, found, err := r.firings.Firing(ctx, string(request.ID))
	if err != nil {
		return nil, false, err
	}
	if !found {
		return r.ReceiptStore.Read(ctx, request)
	}
	input, err := framevalue.EncodeJSON(wire.ItemInput{ID: firing.ScheduleID()})
	if err != nil || input.Digest() != request.InputDigest {
		return nil, false, err
	}
	run, end := firing.Result()
	if errors.Is(end, schedule.ErrPending) {
		return nil, true, end
	}
	reply, err := pluginsdk.EncodeReply(run, end)
	return reply.JSON().Bytes(), true, err
}

// start gives a firing one attempt at a time, whoever asks for it.
func (r *runs) start(ctx context.Context, version string) (schedule.Firing, error) {
	attempted, err, _ := r.attempts.Do(version, func() (any, error) { return r.attempt(ctx, version) })
	firing, _ := attempted.(schedule.Firing)
	return firing, err
}

func (r *runs) attempt(ctx context.Context, version string) (schedule.Firing, error) {
	firing, _, err := r.store.Firing(ctx, version)
	if err != nil {
		return firing, err
	}
	capture, pending := firing.Pending()
	if !pending {
		return firing, nil
	}
	calling, err := framecall.WithInvocation(ctx, capture.Invocation)
	if err != nil {
		return firing, err
	}
	run, err := r.open(calling, firing, capture.Execution)
	if err != nil {
		problem, refused := protocol.RefusalOf(err)
		if !refused {
			return firing, err
		}
		// A requested run was asked for now. An occurrence waits for a busy host
		// and for a Project that is paused or has reached a limit.
		if problem.Recovery == protocol.RecoverWait && !firing.Requested() {
			return firing, nil
		}
		firing, err = firing.Refuse(&frame.Refusal{Code: problem.Code, Message: problem.Message})
	} else {
		firing, err = firing.Start(run)
	}
	if err != nil {
		return firing, err
	}
	return firing, r.store.End(ctx, firing)
}

func (r *runs) open(ctx context.Context, firing schedule.Firing, execution schedule.Execution) (schedule.RunReference, error) {
	options := protocol.CommandOptions{
		IdempotencyKey:       identity.DigestStrings("schedules", firing.Version()).String(),
		IdempotencyNamespace: r.scope,
	}
	destination, err := r.setup.Runtime.StartCaptured(ctx, options, func() (protocol.StartRunRequest, error) {
		start := protocol.StartRunRequest{
			Target: protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
				ProjectID: execution.ProjectID, Title: execution.Title, WorkspaceID: execution.WorkspaceID,
			}}},
			Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: execution.Instructions}},
		}
		if choice := execution.ModelSelection; choice.Model() != "" {
			start.Options = &protocol.RunOptions{Model: &protocol.SessionModel{Provider: choice.Provider(), Model: choice.Model(), ReasoningEffort: choice.ReasoningEffort()}}
		}
		if execution.ProjectID != "" {
			start.Trigger = &protocol.Trigger{Title: cmp.Or(execution.Title, firing.ScheduleID()), TriggerRef: protocol.TriggerRef{
				ProjectID: execution.ProjectID, Source: r.source, Event: "schedule", OccurrenceID: firing.ScheduleID(), OccurrenceVersion: firing.Version(),
			}}
		}
		return start, nil
	})
	return schedule.RunReference{SessionID: destination.SessionID.String(), RunID: destination.RunID.String()}, err
}
