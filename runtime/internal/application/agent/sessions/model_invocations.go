package sessions

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type queryModelInvocationReader interface {
	PageModelInvocations(context.Context, identity.RunID, int64, string, int) ([]runs.ModelInvocationCommit, error)
}

func (c *QueryCoordinator) ListModelInvocationPage(ctx context.Context, query RunQuery, cursor string, limit pagination.RequestedLimit) (pagination.Page[runs.ModelInvocationCommit], error) {
	const namespace = "model-invocations"
	filters := []string{query.ID.String()}
	anchor, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return pagination.Page[runs.ModelInvocationCommit]{}, err
	}
	var beforeStartedAt int64
	var beforeCallID string
	if len(anchor) != 0 {
		if len(anchor) != 2 {
			return pagination.Page[runs.ModelInvocationCommit]{}, pagination.ErrInvalidCursor
		}
		beforeStartedAt, err = strconv.ParseInt(anchor[0], 10, 64)
		if err != nil || anchor[1] == "" {
			return pagination.Page[runs.ModelInvocationCommit]{}, pagination.ErrInvalidCursor
		}
		beforeCallID = anchor[1]
	}
	size, err := limit.Resolve(modelInvocationPageLimit)
	if err != nil {
		return pagination.Page[runs.ModelInvocationCommit]{}, err
	}
	var rows []runs.ModelInvocationCommit
	err = c.readSnapshot(ctx, func(ctx context.Context) error {
		if _, err := c.Run(ctx, query); err != nil {
			return err
		}
		var err error
		rows, err = c.modelInvocations.PageModelInvocations(ctx, query.ID, beforeStartedAt, beforeCallID, size+1)
		return err
	})
	if err != nil {
		return pagination.Page[runs.ModelInvocationCommit]{}, err
	}
	return pagination.PageOf(rows, size, namespace, filters, func(row runs.ModelInvocationCommit) []string {
		return []string{strconv.FormatInt(row.StartedAt.UnixNano(), 10), row.CallID}
	})
}
