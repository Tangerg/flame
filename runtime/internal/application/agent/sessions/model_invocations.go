package sessions

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type InvocationPosition struct {
	StartedAt int64
	CallID    string
}

type queryModelInvocationReader interface {
	EndpointForCaller(context.Context, string) (modelref.EndpointObservation, bool, error)
	LastInvocation(context.Context, identity.RunID) (InvocationPosition, error)
	PageModelInvocations(context.Context, identity.RunID, InvocationPosition, InvocationPosition, int) ([]runs.ModelInvocationCommit, error)
}

// The original dispatch is unique per logical caller. Content references
// must also name the exact physical attempt that produced those bytes.
func (c *QueryCoordinator) ModelAttempt(ctx context.Context, callID, attemptID string) (modelref.EndpointObservation, bool, error) {
	row, found, err := c.modelInvocations.EndpointForCaller(ctx, callID)
	if err != nil || !found || attemptID != "" && row.Snapshot().Invocation.ID != attemptID {
		return modelref.EndpointObservation{}, false, err
	}
	return row, true, nil
}

func (c *QueryCoordinator) ListModelInvocationPage(ctx context.Context, runID identity.RunID, sessionID identity.SessionID, historyID, cursor string, size int) (pagination.Page[runs.ModelInvocationCommit], error) {
	const namespace = "model-invocations"
	filters := []string{sessionID.String(), historyID, runID.String()}
	anchor, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return pagination.Page[runs.ModelInvocationCommit]{}, err
	}
	var after, through InvocationPosition
	if len(anchor) != 0 {
		if len(anchor) != 4 || anchor[1] == "" || anchor[3] == "" {
			return pagination.Page[runs.ModelInvocationCommit]{}, pagination.ErrInvalidCursor
		}
		after.StartedAt, err = strconv.ParseInt(anchor[0], 10, 64)
		if err != nil {
			return pagination.Page[runs.ModelInvocationCommit]{}, pagination.ErrInvalidCursor
		}
		through.StartedAt, err = strconv.ParseInt(anchor[2], 10, 64)
		if err != nil {
			return pagination.Page[runs.ModelInvocationCommit]{}, pagination.ErrInvalidCursor
		}
		after.CallID, through.CallID = anchor[1], anchor[3]
	}
	var rows []runs.ModelInvocationCommit
	err = c.readSnapshot(ctx, func(ctx context.Context) error {
		if _, err := c.RunDetail(ctx, runID, sessionID, historyID); err != nil {
			return err
		}
		var err error
		rows, err = c.modelInvocations.PageModelInvocations(ctx, runID, after, through, size+1)
		if err == nil && len(rows) > size && through.CallID == "" {
			through, err = c.modelInvocations.LastInvocation(ctx, runID)
		}
		return err
	})
	if err != nil {
		return pagination.Page[runs.ModelInvocationCommit]{}, err
	}
	return pagination.PageOf(rows, size, namespace, filters, func(row runs.ModelInvocationCommit) []string {
		return []string{strconv.FormatInt(row.StartedAt.UnixNano(), 10), row.CallID, strconv.FormatInt(through.StartedAt, 10), through.CallID}
	})
}
