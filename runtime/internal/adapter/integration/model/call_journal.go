package model

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/samber/lo"
)

type callStore interface {
	Start(context.Context, modelcall.Call, modelcall.Request) error
	Settle(context.Context, modelcall.Call, modelcall.Outcome) error
	Discard(context.Context, modelcall.Call) error
}

// CallJournal keeps the record of every request that leaves for a model.
type CallJournal struct {
	store   callStore
	publish invalidation.Publish
}

func NewCallJournal(store callStore, publish invalidation.Publish) (*CallJournal, error) {
	if lo.IsNil(store) || publish == nil {
		return nil, errors.New("model: call store and invalidations are required")
	}
	return &CallJournal{store: store, publish: publish}, nil
}

func (j *CallJournal) committed(call modelcall.Call, err error) error {
	if err != nil {
		return err
	}
	notice := invalidation.InSession(invalidation.Usage, call.SessionID)
	if !call.RunID.IsZero() {
		notice = invalidation.InSession(invalidation.Usage, call.SessionID, call.RunID)
	}
	j.publish.Notify(notice)
	return nil
}

var errCallerRequired = errors.New("model: the calling owner's invocation is required")

// journaledModel is a selected model whose every call has a record.
type journaledModel struct {
	journal   *CallJournal
	use       flamemodel.Use
	selection flamemodel.Selection
	profile   modelprovider.Profile
}

func (m journaledModel) begin(ctx context.Context, request modelcall.Request) (modelcall.Call, error) {
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		return modelcall.Call{}, errCallerRequired
	}
	// Keep the monotonic reading for first output and settlement. The store encodes UTC.
	call := modelcall.Call{
		ID: caller.ID, Kind: request.Kind(), Use: m.use, Origin: caller.Origin, Selection: m.selection,
		SessionID: executionctx.SessionID(ctx), RunID: executionctx.RunID(ctx), StartedAt: time.Now(),
	}
	return call, m.journal.committed(call, m.journal.store.Start(ctx, call, request))
}

// end records how the call ended, also when its caller is gone, and returns
// everything that failed.
func (m journaledModel) end(ctx context.Context, call modelcall.Call, response *modelcall.Response, firstOutput *time.Duration, cause error) error {
	ctx = context.WithoutCancel(ctx)
	execution := coreinvocation.ClassifyFailure(cause)
	if response == nil && execution == coreinvocation.FailureNotExecuted {
		return errors.Join(cause, m.journal.committed(call, m.journal.store.Discard(ctx, call)))
	}
	outcome := modelcall.Outcome{
		Response: response, FailureConfirmed: execution == coreinvocation.FailureFailed,
		FirstOutput: firstOutput, FinishedAt: call.StartedAt.Add(time.Since(call.StartedAt)),
	}
	if response != nil && response.Usage() != nil {
		served := cmp.Or(response.ServedModel(), call.Selection.Model())
		cost, err := publishedCost(m.profile, served, *response.Usage())
		outcome.Cost, cause = cost, errors.Join(cause, err)
	}
	outcome.Failure = run.Diagnostic(cause)
	return errors.Join(cause, m.journal.committed(call, m.journal.store.Settle(ctx, call, outcome)))
}
