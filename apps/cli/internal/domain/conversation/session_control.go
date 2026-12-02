package conversation

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type RollbackTarget struct {
	SessionID string
	ToRunID   string
	Scope     protocol.RestoreType
}

func (r RollbackTarget) RestoresFiles() bool {
	return r.Scope == protocol.RestoreFiles || r.Scope == protocol.RestoreBoth
}

func (r RollbackTarget) FilesOnly() bool { return r.Scope == protocol.RestoreFiles }

type RollbackSession struct {
	RollbackTarget
	CommandID             authoring.CommandID
	ExpectedLastRootRunID string
	ExpectedWorkspacePath string
}

func (r RollbackSession) Parameters() protocol.RollbackSessionRequest {
	return protocol.RollbackSessionRequest{
		SessionID:             r.SessionID,
		ToRunID:               r.ToRunID,
		ExpectedLastRootRunID: r.ExpectedLastRootRunID,
		ExpectedWorkspacePath: r.ExpectedWorkspacePath,
		RestoreType:           r.Scope,
	}
}

func (r RollbackSession) Validate() error {
	var problems []error
	if r.CommandID != "" {
		if err := r.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := protocol.ValidateWireTree(r.Parameters()); err != nil {
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("rollback session: %w", err)
	}
	return nil
}

type RollbackRestoration struct {
	DroppedCount  int    `json:"droppedCount"`
	OpeningText   string `json:"openingText,omitzero"`
	OpeningImages int    `json:"openingImages,omitzero"`
}

func (r RollbackRestoration) ValidateFor(target RollbackTarget) error {
	if r.DroppedCount < 0 || r.OpeningImages < 0 ||
		(target.FilesOnly() && r.DroppedCount != 0) ||
		(r.DroppedCount == 0 && (r.OpeningText != "" || r.OpeningImages != 0)) {
		return errors.New("session rollback restoration contradicts the committed scope")
	}
	return nil
}
