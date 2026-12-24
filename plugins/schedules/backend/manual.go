package main

import (
	"context"

	"errors"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func (t toolCommands) runNow(ctx context.Context, command frame.Invocation, input wire.ItemInput) (schedule.RunReference, error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.ID != command.CommandID() {
		return schedule.RunReference{}, errors.New("schedules: manual command differs from its calling owner")
	}
	return t.captureManual(ctx, invocation, command, input)
}

func (t toolCommands) run(ctx context.Context, command frame.Invocation, input wire.ItemInput) (schedule.RunReference, error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return schedule.RunReference{}, errors.New("schedules: manual command requires its calling owner")
	}
	return t.captureManual(ctx, invocation, command, input)
}

func (t toolCommands) captureManual(ctx context.Context, invocation framecall.Invocation, command frame.Invocation, input wire.ItemInput) (result schedule.RunReference, err error) {
	receipt, _, err := pluginstorage.ReadReceipt(ctx, t.db, pluginsdk.ReceiptRequest{
		ID: pluginsdk.CommandID(command.CommandID()), Method: command.Member(), InputDigest: command.Input().Digest(),
	})
	if err != nil {
		return result, err
	}
	if receipt.HasReply() {
		return decodeRunReference(receipt.Reply)
	}
	runs, err := connectRunHost(ctx, t.db, t.runtime, t.source)
	if err != nil {
		return result, err
	}
	admission := manualAdmission{store: t.store, command: command, scheduleID: input.ID, invocation: invocation, scope: runs.scope}
	if err := t.db.RunInTx(ctx, func(ctx context.Context) error { return admission.admit(ctx, t.db) }); err != nil {
		return result, err
	}
	if admission.refusal != nil {
		return result, admission.refusal
	}
	if admission.prepared.Settled() {
		return admission.prepared.ReplayWith(decodeRunReference)
	}
	captured := admission.captured
	if captured.Invocation() != invocation || captured.CommandID() != command.CommandID() || captured.ScheduleID() != input.ID {
		return result, errors.New("schedules: manual request differs from its original capture")
	}
	// The worker would finish a captured run anyway, so the caller can no longer
	// interrupt it.
	return runs.dispatchManual(context.WithoutCancel(ctx), t.store, captured, admission.prepared)
}

func (h remoteRuns) dispatchManual(ctx context.Context, store *sqlite.ScheduleStore, request schedule.ManualRun, command *pluginstorage.Admission[schedule.RunReference]) (schedule.RunReference, error) {
	if command.Settled() {
		return command.ReplayWith(decodeRunReference)
	}
	reference, err := h.admit(ctx, request)
	if problem, refused := hostRefusal(err); refused {
		return refuseManual(ctx, command, problem)
	}
	if err != nil {
		return schedule.RunReference{}, err
	}
	if err := store.AcceptManual(ctx, request, reference, command); err != nil {
		return schedule.RunReference{}, err
	}
	return reference, nil
}

func refuseManual(ctx context.Context, command *pluginstorage.Admission[schedule.RunReference], problem protocol.FailureData) (schedule.RunReference, error) {
	reply, err := pluginsdk.EncodeReply(schedule.RunReference{}, &frame.Refusal{Code: problem.Code, Message: problem.Message}, nil)
	if err != nil {
		return schedule.RunReference{}, err
	}
	if err := command.SettleExternal(ctx, reply, nil); err != nil {
		return schedule.RunReference{}, err
	}
	return reply.Decode()
}

type manualAdmission struct {
	store      *sqlite.ScheduleStore
	command    frame.Invocation
	scheduleID string
	invocation framecall.Invocation
	scope      string

	captured schedule.ManualRun
	prepared *pluginstorage.Admission[schedule.RunReference]
	refusal  error
}

func (m *manualAdmission) admit(ctx context.Context, db framesqlite.Database) error {
	prepared, err := pluginstorage.AdmitCommand[schedule.RunReference](ctx, db, m.command.Member(), m.command.CommandID(), m.command.Input(), nil)
	if errors.Is(err, frame.ErrConflict) {
		m.refusal = pluginsdk.Refuse(err, nil)
		return nil
	}
	if err != nil {
		return err
	}
	m.prepared = prepared
	if prepared.Settled() {
		return nil
	}
	if !prepared.NewlyAdmitted() {
		m.captured, err = m.store.CapturedManual(ctx, m.command.CommandID())
		return err
	}
	definition, err := m.store.Get(ctx, m.scheduleID)
	if err == nil {
		m.captured, err = definition.ManualRun(m.command.CommandID(), time.Now(), m.invocation, m.scope)
	}
	if err == nil {
		return m.store.QueueManual(ctx, m.captured)
	}
	return m.refuse(ctx, err)
}

func (m *manualAdmission) refuse(ctx context.Context, refusal error) error {
	m.refusal = pluginsdk.Refuse(refusal, classify)
	reply, err := pluginsdk.EncodeReply(schedule.RunReference{}, m.refusal, nil)
	if err != nil {
		return err
	}
	return m.prepared.Complete(ctx, reply)
}

func decodeRunReference(reply []byte) (schedule.RunReference, error) {
	reference, err := pluginsdk.DecodeReply[schedule.RunReference](reply)
	if err != nil {
		return schedule.RunReference{}, err
	}
	return reference, reference.Validate()
}
