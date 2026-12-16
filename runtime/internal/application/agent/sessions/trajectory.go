package sessions

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type TrajectoryKind string

const (
	TrajectoryKindRun      TrajectoryKind = "run"
	TrajectoryKindEndpoint TrajectoryKind = "endpoint"
	TrajectoryKindModel    TrajectoryKind = "model"
	TrajectoryKindItem     TrajectoryKind = "item"
)

type TrajectoryEntry interface {
	Position() TrajectoryPosition
}

type TrajectoryRun struct{ Run run.Run }

type TrajectoryModel struct {
	RunID      identity.RunID
	Invocation runs.ModelInvocationCommit
}

type TrajectoryEndpoint struct{ Observation modelref.EndpointObservation }

type TrajectoryItem struct{ Item transcript.Item }

func (s TrajectoryRun) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: s.Run.CreatedAt(), Kind: TrajectoryKindRun, ID: s.Run.ID().String()}
}

func (s TrajectoryModel) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: s.Invocation.StartedAt, Kind: TrajectoryKindModel, ID: s.Invocation.CallID}
}

func (s TrajectoryEndpoint) Position() TrajectoryPosition {
	call := s.Observation.Snapshot().Invocation
	return TrajectoryPosition{OccurredAt: call.StartedAt.UTC(), Kind: TrajectoryKindEndpoint, ID: call.ID}
}

func (s TrajectoryItem) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: s.Item.OccurredAt(), Kind: TrajectoryKindItem, ID: s.Item.ID().String()}
}

type TrajectoryPosition struct {
	OccurredAt time.Time
	Kind       TrajectoryKind
	ID         string
}

const trajectoryKeyFields = 3

func (p TrajectoryPosition) key() []string {
	key := [trajectoryKeyFields]string{strconv.FormatInt(p.OccurredAt.UnixNano(), 10), string(p.Kind), p.ID}
	return key[:]
}

func (p TrajectoryPosition) validate() error {
	switch p.Kind {
	case TrajectoryKindRun:
		return identity.ValidateRun(p.ID)
	case TrajectoryKindModel, TrajectoryKindEndpoint:
		return runs.ValidateInvocation(p.ID)
	case TrajectoryKindItem:
		return identity.ValidateItem(p.ID)
	default:
		return errors.New("sessions: unknown trajectory kind")
	}
}

func (c *QueryCoordinator) ListTrajectoryPage(ctx context.Context, sessionID identity.SessionID, includeDescendants bool, cursor string, limit pagination.RequestedLimit) (pagination.Page[TrajectoryEntry], error) {
	const namespace = "session-trajectory"
	if err := sessionID.Validate(); err != nil {
		return pagination.Page[TrajectoryEntry]{}, err
	}
	filters := []string{sessionID.String(), strconv.FormatBool(includeDescendants)}
	key, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return pagination.Page[TrajectoryEntry]{}, err
	}
	anchor, err := trajectoryAnchor(key)
	if err != nil {
		return pagination.Page[TrajectoryEntry]{}, err
	}
	size, err := limit.Resolve(trajectoryPageLimit)
	if err != nil {
		return pagination.Page[TrajectoryEntry]{}, err
	}
	rows, more, err := c.sessions.PageTrajectory(ctx, sessionID, includeDescendants, anchor, size)
	if err != nil {
		return pagination.Page[TrajectoryEntry]{}, err
	}
	page := pagination.Page[TrajectoryEntry]{Rows: rows}
	if more {
		page.NextCursor, err = pagination.Encode(namespace, filters, rows[len(rows)-1].Position().key())
		if err != nil {
			return pagination.Page[TrajectoryEntry]{}, err
		}
	}
	return page, nil
}

func trajectoryAnchor(key []string) (*TrajectoryPosition, error) {
	if len(key) == 0 {
		return nil, nil
	}
	if len(key) != trajectoryKeyFields {
		return nil, pagination.ErrInvalidCursor
	}
	occurredAt, err := strconv.ParseInt(key[0], 10, 64)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	position := TrajectoryPosition{OccurredAt: time.Unix(0, occurredAt).UTC(), Kind: TrajectoryKind(key[1]), ID: key[2]}
	if err := position.validate(); err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	return &position, nil
}
