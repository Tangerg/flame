package conversation

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type RollbackTarget struct {
	SessionID string
	ToRunID   string
	Scope     protocol.RollbackScope
}

func (r RollbackTarget) RestoresFiles() bool {
	return r.Scope == protocol.RollbackFiles || r.Scope == protocol.RollbackHistoryAndFiles
}

func (r RollbackTarget) FilesOnly() bool { return r.Scope == protocol.RollbackFiles }

type RollbackSession struct {
	RollbackTarget
	CommandID authoring.CommandID
	Preview   protocol.Preview
	Removed   int
}

func (r RollbackSession) Validate() error {
	var problems []error
	if r.CommandID != "" {
		if err := r.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := protocol.ValidateWireTree(r.Preview); err != nil {
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("rollback session: %w", err)
	}
	return nil
}

type RollbackRestoration struct {
	DraftID      string            `json:"draftId,omitempty"`
	DroppedCount int               `json:"droppedCount"`
	Opening      authoring.Message `json:"opening"`
}

func (r RollbackRestoration) ValidateFor(target RollbackTarget) error {
	if r.DroppedCount < 0 || (target.FilesOnly() && r.DroppedCount != 0) || (r.DroppedCount == 0 && r.DraftID != "") {
		return errors.New("session rollback restoration contradicts the committed scope")
	}
	if !r.Opening.IsEmpty() {
		if r.DraftID == "" {
			return errors.New("rollback draft has no identity")
		}
		return r.Opening.ValidateDraft()
	}
	return nil
}
