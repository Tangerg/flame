package delivery

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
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
	f := sessions.TrajectoryFilter{SessionID: id, HistoryID: in.HistoryID, RunID: runID, IncludeChildren: in.IncludeChildren, ItemID: item, Kind: sessions.TrajectoryKind(in.Kind)}
	if in.Cursor != "" {
		if err := h.Queries.CheckTrajectory(ctx, f); err != nil {
			return nil, wireItemScopeError(err)
		}
	}
	return frozenPage(ctx, h, in.SessionKey, TrajectoryList, f, in.Cursor, size, func() ([]protocol.Trace, error) {
		projection, err := h.trajectory(ctx, f, false)
		if err != nil {
			return nil, wireItemScopeError(err)
		}
		return projection.Entries, nil
	})
}

func (h *handler) trajectory(ctx context.Context, f sessions.TrajectoryFilter, export bool) (*protocol.Trajectory, error) {
	out := &protocol.Trajectory{Format: protocol.TrajectoryFormat, Revision: protocol.Version, SessionKey: protocol.SessionKey{SessionID: f.SessionID.String(), HistoryID: f.HistoryID}}
	_, delegated := operation.ActorFrom(ctx)
	notes := make(map[string][]annotation.Entry)
	tools := make(map[string][]runs.OwnedToolAttempt)
	blobs := archiveBlobs{}
	// Only live Runs need the registry. Preserve their places across batches
	// and read their controls together after the walk.
	var live []sessions.RunRecord
	var positions []int
	projection := h.items()
	if export {
		projection.reference = blobs.reference
	}
	err := h.Queries.WalkTrajectory(ctx, f, export, func(ctx context.Context, batch sessions.TrajectoryBatch) error {
		if out.ObservedAt.IsZero() {
			out.ObservedAt = time.Now().UTC()
		}
		for _, note := range batch.Annotations {
			if !delegated {
				id := note.Subject.ItemID.String()
				notes[id] = append(notes[id], note)
			}
		}
		for _, tool := range batch.Tools {
			id := tool.ItemID.String()
			tools[id] = append(tools[id], tool)
		}
		for _, entry := range batch.Entries {
			pos := entry.Position()
			kind := string(pos.Kind)
			row := protocol.Trace{ID: kind + ":" + pos.ID, Kind: kind, SessionID: out.SessionID, OccurredAt: pos.OccurredAt}
			switch source := entry.(type) {
			case sessions.TrajectoryRun:
				row.RunID = pos.ID
				row.Summary = string(presentRunStatus(source.State()))
				row.Evidence = []protocol.Ref{{Type: "Run", ID: pos.ID}}
				if export {
					if source.State().IsTerminal() {
						out.Runs = append(out.Runs, h.presentRun(ctx, source.RunRecord, runs.ControlState{}))
					} else {
						positions = append(positions, len(out.Runs))
						live = append(live, source.RunRecord)
						out.Runs = append(out.Runs, protocol.Run{})
					}
				}
			case sessions.TrajectoryModelCall:
				row.RunID, row.CallID = source.RunID.String(), pos.ID
				row.Summary = source.Model() + " · " + string(modelCallStates.mustWire(source.State))
				row.Evidence = []protocol.Ref{{Type: "ModelCall", ID: pos.ID}}
				if export {
					call, found, err := h.Queries.ModelCall(ctx, f.SessionID, f.HistoryID, pos.ID)
					if err == nil && !found {
						err = fmt.Errorf("delivery: model call %q left its trajectory", pos.ID)
					}
					if err != nil {
						return err
					}
					value, err := presentModelCall(ctx, out.SessionKey, call, blobs.exchange)
					if err != nil {
						return err
					}
					out.Calls = append(out.Calls, *value)
				}
			case sessions.TrajectoryItem:
				item, err := projection.publicItem(ctx, source.Item)
				if err != nil {
					return err
				}
				row.RunID, row.ItemID = item.RunID, item.ID
				row.Summary = string(item.Kind) + " · " + string(item.State)
				row.Evidence = []protocol.Ref{{Type: "Item", ID: item.ID}}
				row.Effects = item.Body.Effects
				row.EvidenceDigest = item.EvidenceDigest
				// The ledger is linked to the retained item. An old observation
				// names its own evidence, even after its provider is withdrawn.
				if item.Body.Type != protocol.BodyRestricted {
					for _, note := range notes[item.ID] {
						value, err := presentAnnotation(note)
						if err != nil {
							return err
						}
						row.Annotations = append(row.Annotations, *value)
					}
				}
				for _, attempt := range tools[item.ID] {
					id := protocol.ContentDigest([]byte(attempt.CallID + "\x00" + attempt.SegmentID.String()))
					kind := string(sessions.TrajectoryKindToolAttempt)
					out.Entries = append(out.Entries, protocol.Trace{ID: kind + ":" + id, Kind: kind, SessionID: out.SessionID, RunID: row.RunID, ItemID: item.ID, OccurredAt: attempt.StartedAt, Summary: string(attempt.State), Evidence: row.Evidence})
				}
				if f.Kind == sessions.TrajectoryKindToolAttempt {
					continue
				}
				if export {
					out.Items = append(out.Items, item)
				}
			default:
				return fmt.Errorf("delivery: unexpected trajectory evidence %T", entry)
			}
			out.Entries = append(out.Entries, row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	controls := h.runControls(live)
	for i, record := range live {
		out.Runs[positions[i]] = h.presentRun(ctx, record, controls[record.ID()])
	}
	slices.SortFunc(out.Entries, func(a, b protocol.Trace) int {
		return cmp.Or(a.OccurredAt.Compare(b.OccurredAt), cmp.Compare(a.ID, b.ID))
	})
	out.Blobs = blobs.values
	return out, nil
}
