package delivery

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const TrajectoryList Name = "trajectory.list"

func registerSessionTrajectory(registry *Registry) {
	registry.query(MethodMeta{Name: TrajectoryList, GoName: "ListTrajectory",
		Materializes:    []Name{RunsList, ItemsList, ModelCallsGet},
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged},
		CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*handler).ListTrajectory)
}

func (h *handler) ListTrajectory(ctx context.Context, in protocol.ListTrajectoryRequest) (*protocol.Page[protocol.Trace], error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	runID, err := optionalRunParameter(in.RunID)
	if err != nil {
		return nil, err
	}
	item, err := wireIdentity("itemId", in.ItemID, identity.ParseOptionalItem)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	f := sessions.TrajectoryFilter{
		SessionID: id, HistoryID: in.HistoryID, RunID: runID, ItemID: item, Kind: sessions.TrajectoryKind(in.Kind),
		IncludeChildren: runID.IsZero() || in.IncludeChildren,
	}
	if in.Cursor != "" {
		if err := h.Queries.CheckTrajectory(ctx, f); err != nil {
			return nil, wireItemScopeError(err)
		}
	}
	return frozenPage(ctx, h, in.SessionKey, TrajectoryList, f, in.Cursor, size, func() ([]protocol.Trace, error) {
		view := trajectoryView{out: protocol.Trajectory{SessionKey: in.SessionKey}, items: h.items()}
		if err := h.Queries.ListTrajectory(ctx, f, &view); err != nil {
			return nil, wireItemScopeError(err)
		}
		view.sortTimeline()
		return view.out.Entries, nil
	})
}

type trajectoryView struct {
	out   protocol.Trajectory
	items itemProjection
}

func (v *trajectoryView) sortTimeline() {
	slices.SortFunc(v.out.Entries, func(a, b protocol.Trace) int {
		return cmp.Or(a.OccurredAt.Compare(b.OccurredAt), cmp.Compare(a.ID, b.ID))
	})
}

func (v *trajectoryView) TraceRun(id identity.RunID, at time.Time, state run.State) {
	key := id.String()
	kind := string(sessions.TrajectoryKindRun)
	v.out.Entries = append(v.out.Entries, protocol.Trace{
		ID: kind + ":" + key, Kind: kind, SessionID: v.out.SessionID, RunID: key,
		OccurredAt: at, Summary: string(presentRunStatus(state)),
		Evidence: []protocol.Ref{{Type: "Run", ID: key}},
	})
}

func (v *trajectoryView) TraceCall(id string, owner identity.RunID, at time.Time, model string, state modelcall.State) {
	kind := string(sessions.TrajectoryKindModelCall)
	v.out.Entries = append(v.out.Entries, protocol.Trace{
		ID: kind + ":" + id, Kind: kind, SessionID: v.out.SessionID, RunID: owner.String(), CallID: id,
		OccurredAt: at, Summary: model + " · " + string(modelCallStates.mustWire(state)),
		Evidence: []protocol.Ref{{Type: "ModelCall", ID: id}},
	})
}

func (v *trajectoryView) TraceAttempt(attempt runs.OwnedToolAttempt) {
	key := protocol.ContentDigest([]byte(attempt.CallID + "\x00" + attempt.SegmentID.String()))
	kind := string(sessions.TrajectoryKindToolAttempt)
	id := attempt.ItemID.String()
	v.out.Entries = append(v.out.Entries, protocol.Trace{
		ID: kind + ":" + key, Kind: kind, SessionID: v.out.SessionID, RunID: attempt.RunID.String(), ItemID: id,
		OccurredAt: attempt.StartedAt, Summary: string(attempt.State),
		Evidence: []protocol.Ref{{Type: "Item", ID: id}},
	})
}

func (v *trajectoryView) TraceItem(ctx context.Context, source sessions.ItemRecord, notes []annotation.Entry) error {
	item, err := v.items.publicItem(ctx, source)
	if err != nil {
		return err
	}
	kind := string(sessions.TrajectoryKindItem)
	row := protocol.Trace{
		ID: kind + ":" + item.ID, Kind: kind, SessionID: v.out.SessionID, RunID: item.RunID, ItemID: item.ID,
		OccurredAt: source.OccurredAt(), Summary: string(item.Kind) + " · " + string(item.State),
		Evidence: []protocol.Ref{{Type: "Item", ID: item.ID}}, Effects: item.Body.Effects, EvidenceDigest: item.EvidenceDigest,
	}
	// An observation names the original evidence, even after its provider is withdrawn.
	if _, delegated := operation.ActorFrom(ctx); !delegated && item.Body.Type != protocol.BodyRestricted {
		for _, note := range notes {
			value, err := presentAnnotation(note)
			if err != nil {
				return err
			}
			row.Annotations = append(row.Annotations, *value)
		}
	}
	v.out.Entries = append(v.out.Entries, row)
	if v.out.Format == protocol.TrajectoryFormat {
		v.out.Items = append(v.out.Items, item)
	}
	return nil
}

type trajectoryExport struct {
	trajectoryView
	handler      *handler
	blobs        archiveBlobs
	throughRunID string
}

func (x *trajectoryExport) ExportRun(ctx context.Context, record sessions.RunRecord) {
	// The session is claimed idle for the entire export.
	source := x.handler.presentRun(ctx, record, runs.ControlState{})
	if source.ParentRunID == "" {
		x.throughRunID = source.ID
	}
	x.out.Runs = append(x.out.Runs, source)
	x.TraceRun(record.ID(), record.Run.CreatedAt(), record.State())
}

func (x *trajectoryExport) ExportCall(ctx context.Context, call sessions.ModelCall) error {
	value, err := presentModelCall(ctx, x.out.SessionKey, call, x.blobs.exchange)
	if err != nil {
		return err
	}
	x.out.Calls = append(x.out.Calls, *value)
	x.TraceCall(call.ID, call.RunID, call.StartedAt, cmp.Or(call.ServedModel, call.Selection.Model()), call.State)
	return nil
}
