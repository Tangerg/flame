package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func historyProposal(t *testing.T, e *delivery.Endpoint, id, through string, kind protocol.HistoryKind) protocol.HistoryProposal {
	t.Helper()
	info, err := e.Call[protocol.GetSessionRequest, *protocol.SessionInfo](t.Context(), delivery.SessionsGet, protocol.GetSessionRequest{SessionID: id}, protocol.CommandOptions{})
	if err != nil {
		t.Fatal(err)
	}
	selection := protocol.HistoryProposal{SessionKey: protocol.SessionKey{SessionID: id, HistoryID: info.HistoryID}, Kind: kind, Boundary: protocol.Boundary{Position: protocol.BoundaryThrough, RunID: through}}
	if kind == protocol.HistoryFork {
		selection.Destination = &protocol.CreateSessionRequest{WorkspaceID: info.WorkspaceID, ProjectID: info.ProjectID, Isolated: new(info.Isolated)}
		if through == "" {
			selection.Boundary.Position = protocol.BoundaryLatest
		}
	} else if through == "" {
		selection.Boundary.Position = protocol.BoundaryBeginning
	}
	return selection
}
func reviewChange(t *testing.T, e *delivery.Endpoint, proposal protocol.HistoryProposal) *protocol.HistoryPreview {
	t.Helper()
	review, err := e.Call[protocol.HistoryProposal, *protocol.HistoryPreview](t.Context(), "history.preview", proposal, protocol.CommandOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return review
}
func reviewRollback(t *testing.T, e *delivery.Endpoint, id, through string, scope protocol.RollbackScope) protocol.Confirmation {
	t.Helper()
	proposal := historyProposal(t, e, id, through, protocol.HistoryRollback)
	proposal.Scope = scope
	return protocol.Confirmation{Preview: reviewChange(t, e, proposal).Preview}
}
func reviewFork(t *testing.T, e *delivery.Endpoint, id, through, title string, task bool) *protocol.HistoryPreview {
	t.Helper()
	proposal := historyProposal(t, e, id, through, protocol.HistoryFork)
	proposal.Destination.Title = title
	proposal.NewTask = task
	return reviewChange(t, e, proposal)
}
