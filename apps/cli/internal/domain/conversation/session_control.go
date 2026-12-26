package conversation

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type RollbackTarget struct {
	SessionID string                 `json:"sessionId"`
	ToRunID   string                 `json:"toRunId"`
	Scope     protocol.RollbackScope `json:"scope"`
}

func (r RollbackTarget) RestoresFiles() bool {
	return r.Scope == protocol.RollbackFiles || r.Scope == protocol.RollbackHistoryAndFiles
}

func (r RollbackTarget) FilesOnly() bool { return r.Scope == protocol.RollbackFiles }

type RollbackSession struct {
	RollbackTarget
	Preview protocol.Preview `json:"preview"`
	Removed int              `json:"removed"`
}

func (r RollbackSession) Validate() error {
	if err := protocol.ValidateWireTree(r.Preview); err != nil {
		return fmt.Errorf("rollback session: %w", err)
	}
	return nil
}

// RollbackRestoration is what a rollback gave back. The opening is the prompt
// that had started the removed Runs.
type RollbackRestoration struct {
	DroppedCount int               `json:"droppedCount"`
	Opening      authoring.Message `json:"opening"`
}

func (r RollbackRestoration) Validate() error {
	if r.DroppedCount < 0 || r.DroppedCount == 0 && !r.Opening.IsEmpty() {
		return errors.New("rollback gives back the prompt of a run that it did not remove")
	}
	if r.Opening.IsEmpty() {
		return nil
	}
	return r.Opening.ValidateDraft()
}
