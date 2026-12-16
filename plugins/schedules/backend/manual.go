package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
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
	receipt, err := pluginstorage.ReadReceipt(ctx, t.db, pluginsdk.ReceiptRequest{
		ID: pluginsdk.CommandID(command.CommandID()), Method: command.Member(), InputDigest: command.Input().Digest(),
	})
	if err != nil {
		return result, err
	}
	if receipt.HasReply() {
		return decodeRunReference(receipt.Reply)
	}
	sessionID, runID, err := manualRunIdentity(invocation, command.CommandID())
	if err != nil {
		return result, err
	}
	runs, err := connectRunHost(ctx, t.db, t.runtime)
	if err != nil {
		return result, err
	}
	admission := manualAdmission{store: t.store, command: command, scheduleID: input.ID, invocation: invocation, sessionID: sessionID, runID: runID}
	if err := t.db.RunInTx(ctx, func(ctx context.Context) error { return admission.admit(ctx, t.db) }); err != nil {
		return result, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	if admission.refusal != nil {
		return result, admission.refusal
	}
	if admission.prepared.Settled() {
		return admission.prepared.ReplayWith(decodeRunReference)
	}
	captured := admission.captured
	if captured.Invocation() != invocation || captured.CommandID() != command.CommandID() || captured.ScheduleID() != input.ID || captured.SessionID() != sessionID {
		return result, errors.New("schedules: manual request differs from its original capture")
	}
	return runs.dispatchManual(ctx, t.store, captured, admission.prepared)
}

func (h remoteRuns) dispatchManual(ctx context.Context, store *sqlite.ScheduleStore, request schedule.ManualRun, command *pluginstorage.Admission[schedule.RunReference]) (schedule.RunReference, error) {
	reference := schedule.NewRunReference(request)
	if command.Settled() {
		original, err := command.ReplayWith(decodeRunReference)
		if err == nil && original != reference {
			return schedule.RunReference{}, errors.New("schedules: original manual receipt differs from capture")
		}
		return original, err
	}
	if err := h.admit(ctx, request); err != nil {
		return schedule.RunReference{}, err
	}
	if err := store.AcceptManual(ctx, request, command); err != nil {
		return schedule.RunReference{}, err
	}
	return reference, nil
}

func manualRunIdentity(invocation framecall.Invocation, commandID string) (identity.SessionID, identity.RunID, error) {
	identityInput, err := json.Marshal([2]string{invocation.Target.Reference, commandID})
	if err != nil {
		return identity.SessionID{}, identity.RunID{}, err
	}
	digest := sha256.Sum256(identityInput)
	suffix := hex.EncodeToString(digest[:])
	sessionID, err := identity.NewSession(suffix)
	if err != nil {
		return identity.SessionID{}, identity.RunID{}, err
	}
	runID, err := identity.NewRun(suffix)
	return sessionID, runID, err
}

type manualAdmission struct {
	store      *sqlite.ScheduleStore
	command    frame.Invocation
	scheduleID string
	invocation framecall.Invocation
	sessionID  identity.SessionID
	runID      identity.RunID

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
		m.captured, err = m.store.CapturedManual(ctx, m.runID)
		return err
	}
	definition, err := m.store.Get(ctx, m.scheduleID)
	if err == nil {
		m.captured, err = definition.ManualRun(m.command.CommandID(), m.sessionID, m.runID, time.Now(), m.invocation)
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
