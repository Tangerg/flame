package coordination

import (
	"context"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type ListInput struct {
	Scope    agentmemory.Scope
	Location Location
	Cursor   string
	Limit    pagination.RequestedLimit
}

func (c *Coordinator) List(ctx context.Context, input ListInput) (pagination.Page[agentmemory.Item], error) {
	project, err := c.project(input.Scope, input.Location)
	if err != nil {
		return pagination.Page[agentmemory.Item]{}, err
	}
	return c.store.ListPage(ctx, input.Scope, project, input.Cursor, input.Limit)
}
