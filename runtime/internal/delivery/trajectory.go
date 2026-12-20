package delivery

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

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
		Materializes:    []Name{RunsList, ItemsList, InvocationsList, InvocationsAttempts},
		Errors:          []error{protocol.ErrNotFound, protocol.ErrHistoryChanged},
		CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*Handler).ListTrajectory)
}

func (s *Handler) ListTrajectory(ctx context.Context, in protocol.ListTrajectoryRequest) (*protocol.Page[protocol.Trace], error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.HistoryID == "" || in.IncludeChildren && in.RunID == "" {
		return nil, protocol.ErrInvalidParams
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
	f := sessions.TrajectoryFilter{SessionID: id, HistoryID: in.HistoryID, RunID: runID, IncludeChildren: in.IncludeChildren, ItemID: item, Kind: in.Kind}
	if in.Cursor != "" {
		if err := s.queries.CheckTrajectory(ctx, f); err != nil {
			return nil, wireItemScopeError(err)
		}
	}
	return frozenPage(ctx, s, TrajectoryList, f, in.Cursor, size, func() ([]protocol.Trace, error) {
		projection, err := s.trajectory(ctx, f, false)
		if err != nil {
			return nil, wireItemScopeError(err)
		}
		return projection.Entries, nil
	})
}

func (s *Handler) trajectory(ctx context.Context, f sessions.TrajectoryFilter, export bool) (*protocol.Trajectory, error) {
	provider, err := s.feedbackProvider(ctx)
	if err != nil {
		return nil, err
	}
	out := &protocol.Trajectory{Format: "flame.trajectory", Revision: protocol.TrajectoryRevision, SessionKey: protocol.SessionKey{SessionID: f.SessionID.String(), HistoryID: f.HistoryID}}
	_, delegated := operation.ActorFrom(ctx)
	notes := make(map[string][]annotation.Entry)
	tools := make(map[string][]sessions.RecordedToolAttempt)
	blobs := archiveBlobs{}
	projection := s.items()
	if export {
		projection.reference = blobs.reference
	}
	err = s.queries.WalkTrajectory(ctx, f, export, func(tx context.Context, batch sessions.TrajectoryBatch) error {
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
			id := tool.Invocation.ItemID.String()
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
				row.Effects = presentEffects(source.Run)
				row.Evidence = []protocol.Ref{{Type: "Run", ID: pos.ID}}
				if export {
					out.Runs = append(out.Runs, s.presentWork(tx, source.RunRecord, s.runStreams.ControlState(source.Run)))
				}
			case sessions.TrajectoryModel:
				row.RunID, row.CallID = source.RunID.String(), pos.ID
				row.Summary = source.Invocation.Purpose.String() + " · " + string(source.Invocation.State)
				row.Evidence = []protocol.Ref{{Type: "Invocation", ID: pos.ID}}
				if export {
					out.Calls = append(out.Calls, presentInvocation(tx, out.SessionKey, source.RunID, source.Invocation))
				}
			case sessions.TrajectoryEndpoint:
				observed := source.Observation
				row.RunID, row.CallID, row.AttemptID = observed.Snapshot().RunID.String(), observed.CallerID(), pos.ID
				row.Summary = observed.ServedModel() + " · " + string(attemptStates.mustWire(observed.State()))
				row.Evidence = []protocol.Ref{{Type: "Attempt", ID: pos.ID}}
				if export {
					value, err := s.presentAttempt(tx, observed)
					if err != nil {
						return err
					}
					for _, ref := range []*protocol.Content{value.Request, value.Response} {
						if err := blobs.capture(tx, s, ref); err != nil {
							return err
						}
					}
					out.Attempts = append(out.Attempts, value)
				}
			case sessions.TrajectoryItem:
				item, err := projection.publicItem(tx, source.Item)
				if err != nil {
					return err
				}
				row.RunID, row.ItemID = item.RunID, item.ID
				row.Summary = string(item.Kind) + " · " + string(item.State)
				row.Evidence = []protocol.Ref{{Type: "Item", ID: item.ID}}
				row.Effects = item.Body.Effects
				if provider != nil || len(notes[item.ID]) > 0 {
					target, err := itemEvidence(item)
					if err != nil {
						return err
					}
					if target != nil {
						if provider != nil {
							target.Sources = []protocol.Source{*provider}
							row.Feedback, item.Feedback = target, target
						}
						for _, note := range notes[item.ID] {
							if note.Subject.Digest != target.Digest {
								continue
							}
							value, err := presentAnnotation(note)
							if err != nil {
								return err
							}
							row.Annotations = append(row.Annotations, *value)
						}
					}
				}
				for _, call := range tools[item.ID] {
					attempt := call.Invocation
					id := protocol.ContentDigest([]byte(attempt.CallID + "\x00" + attempt.SegmentID.String()))
					out.Entries = append(out.Entries, protocol.Trace{ID: "toolAttempt:" + id, Kind: "toolAttempt", SessionID: out.SessionID, RunID: row.RunID, ItemID: item.ID, OccurredAt: attempt.StartedAt, Summary: string(attempt.State), Evidence: row.Evidence})
				}
				if f.Kind == "toolAttempt" {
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
	slices.SortFunc(out.Entries, func(a, b protocol.Trace) int {
		return cmp.Or(a.OccurredAt.Compare(b.OccurredAt), cmp.Compare(a.ID, b.ID))
	})
	out.Blobs = blobs.values
	return out, nil
}
