package conversation

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type RunQuery struct {
	SessionID          string
	Statuses           []protocol.RunStatus
	IncludeDescendants bool
	Cursor             string
	PageSize           PageSize
}

func (r RunQuery) Validate() error {
	if r.SessionID != "" {
		if err := protocol.ValidateSessionID(r.SessionID); err != nil {
			return fmt.Errorf("run query: %w", err)
		}
	}
	statuses := r.Statuses
	if len(statuses) == 0 {
		statuses = nil
	}
	if err := protocol.ValidateWireTree(protocol.ListRunsRequest{PageQuery: protocol.PageQuery{Cursor: r.Cursor}, Status: statuses}); err != nil {
		return fmt.Errorf("run query statuses %q: %w", r.Statuses, err)
	}
	return nil
}

type RunPage struct {
	Items      []Run
	NextCursor string
}

func (r RunPage) Validate() error {
	seen := make(map[string]struct{}, len(r.Items))
	for index, run := range r.Items {
		if err := run.Validate(); err != nil {
			return fmt.Errorf("run page item %d: %w", index+1, err)
		}
		if _, duplicate := seen[run.ID]; duplicate {
			return fmt.Errorf("run page repeats id %q", run.ID)
		}
		seen[run.ID] = struct{}{}
	}
	return nil
}
