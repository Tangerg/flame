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
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"golang.org/x/sync/singleflight"
)

// scheduler carries every firing to its end, whoever asked for it. One firing always
// starts under the same key, so Runtime answers a repeated attempt with the Run
// that it already started.
type scheduler struct {
	db       framesqlite.Database
	store    *sqlite.ScheduleStore
	setup    backend.Setup
	source   protocol.Source
	scope    string
	attempts singleflight.Group
}

// connect binds the private database to the Runtime store that ctx's call
// reaches. The backend serves no call before that.
func (s *scheduler) connect(ctx context.Context) error {
	discovery, err := s.setup.Runtime.Discover(ctx)
	if err != nil {
		return err
	}
	s.scope = discovery.Scope
	return pluginstorage.BindRuntimeTarget(ctx, s.db, discovery.Store)
}

func (s *scheduler) request(ctx context.Context, command frame.Invocation, input wire.ItemInput) (schedule.RunReference, error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || s.setup.Runtime == nil {
		return schedule.RunReference{}, errors.New("schedules: a requested run needs a connected caller")
	}
	return pluginstorage.Once(ctx, s.db, command, func(ctx context.Context) (schedule.RunReference, error) {
		if err := s.db.RunInTx(ctx, func(ctx context.Context) error {
			original, repeated, err := s.store.Firing(ctx, command.CommandID())
			if repeated && original.ScheduleID() != input.ID {
				return frame.ErrConflict
			}
			if err != nil || repeated {
				return err
			}
			scheduled, _, err := s.store.Get(ctx, input.ID)
			if err != nil {
				return err
			}
			firing, err := scheduled.Request(command.CommandID(), time.Now(), invocation)
			if err != nil {
				return err
			}
			return s.store.Capture(ctx, firing)
		}); err != nil {
			return schedule.RunReference{}, pluginsdk.Refuse(err, classify)
		}
		// The worker would start a captured run anyway, so its caller can no longer
		// take it back.
		firing, err := s.settle(context.WithoutCancel(ctx), command.CommandID())
		if err != nil {
			return schedule.RunReference{}, err
		}
		return firing.Result()
	})
}

// The local edit and its reply commit together. A pause or deletion cannot
// report success while the original opening could still arrive at Runtime.
type receipts struct {
	pluginstorage.ReceiptStore
	firings *sqlite.ScheduleStore
}

func (r receipts) Read(ctx context.Context, request pluginsdk.ReceiptRequest) (jsontext.Value, bool, error) {
	if request.Method != wire.RunNow {
		reply, found, err := r.ReceiptStore.Read(ctx, request)
		if err == nil && found && (request.Method == wire.Update || request.Method == wire.Delete) {
			_, pending, err := r.firings.Withdrawal(ctx, string(request.ID))
			if err != nil {
				return nil, true, err
			}
			if pending {
				return nil, true, schedule.ErrPending
			}
		}
		return reply, found, err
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

// A command and the worker can both try the same firing. A withdrawal must
// still be able to retire the opening key while that attempt is in flight.
func (s *scheduler) settle(ctx context.Context, version string) (schedule.Firing, error) {
	attempted, err, _ := s.attempts.Do(version, func() (any, error) { return s.attempt(ctx, version) })
	firing, _ := attempted.(schedule.Firing)
	return firing, err
}

func (s *scheduler) attempt(ctx context.Context, version string) (schedule.Firing, error) {
	firing, _, err := s.store.Firing(ctx, version)
	if err != nil {
		return firing, err
	}
	if firing.Withdrawing() {
		return firing, s.withdraw(ctx, firing)
	}
	capture, pending := firing.Captured()
	if !pending {
		return firing, nil
	}
	calling, err := framecall.WithInvocation(ctx, capture.Invocation)
	if err != nil {
		return firing, err
	}
	run, err := s.open(calling, firing, capture.Execution)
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
		firing, err = firing.Refuse(problem)
	} else {
		firing, err = firing.Start(run)
	}
	if err != nil {
		return firing, err
	}
	return firing, s.store.End(ctx, firing)
}

func (s *scheduler) opening(version string) protocol.CommandOptions {
	return protocol.CommandOptions{
		IdempotencyKey:       identity.DigestStrings("schedules", version).String(),
		IdempotencyNamespace: s.scope,
	}
}

// A request can still be on its way when a lookup finds nothing. Retiring
// its key either excludes the late start or loses to the original admission.
func (s *scheduler) withdraw(ctx context.Context, firing schedule.Firing) error {
	version := firing.Version()
	ctx, err := s.setup.Background(ctx)
	if err != nil {
		return err
	}
	options := s.opening(version)
	key := options.IdempotencyKey
	_, err = s.setup.Runtime.RetireCommand(ctx, protocol.RetireCommandRequest{Key: key}, protocol.CommandOptions{
		IdempotencyKey:       identity.DigestStrings("schedules", "withdraw", version).String(),
		IdempotencyNamespace: s.scope,
	})
	if err == nil {
		return s.store.Retire(ctx, version)
	}
	if !errors.Is(err, protocol.ErrKeyConflict) {
		return err
	}
	original, err := s.setup.Runtime.GetCommand(ctx, protocol.GetCommandRequest{Key: key, IncludeResult: new(false)})
	if err != nil {
		return err
	}
	started, err := original.RunAdmission(s.scope, "runs.start", key)
	if errors.Is(err, protocol.ErrCommandRetired) {
		// The withdrawal survived longer than the reply that confirmed it.
		return s.store.Retire(ctx, version)
	}
	if err != nil {
		return err
	}
	firing, err = firing.Start(schedule.RunReference{SessionID: started.SessionID, RunID: started.RunID})
	if err != nil {
		return err
	}
	return s.store.End(ctx, firing)
}

func (s *scheduler) open(ctx context.Context, firing schedule.Firing, execution schedule.Execution) (schedule.RunReference, error) {
	options := s.opening(firing.Version())
	destination, err := s.setup.Runtime.StartCaptured(ctx, options, func() (protocol.StartRunRequest, error) {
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
				ProjectID: execution.ProjectID, Source: s.source, Event: "schedule", OccurrenceID: firing.ScheduleID(), OccurrenceVersion: firing.Version(),
			}}
		}
		return start, nil
	})
	return schedule.RunReference{SessionID: destination.SessionID.String(), RunID: destination.RunID.String()}, err
}
