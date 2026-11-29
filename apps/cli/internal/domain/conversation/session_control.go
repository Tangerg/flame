package conversation

import (
	"errors"
	"fmt"
	"strings"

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

type InputContent struct {
	Kind     protocol.ContentBlockType
	Text     string
	MimeType string
	Data     []byte
}

func (i InputContent) Validate() error {
	switch i.Kind {
	case protocol.ContentBlockText:
		if strings.TrimSpace(i.Text) == "" || i.MimeType != "" || len(i.Data) != 0 {
			return errors.New("text input content is malformed")
		}
	case protocol.ContentBlockImage:
		if strings.TrimSpace(i.MimeType) == "" || len(i.Data) == 0 || i.Text != "" {
			return errors.New("image input content is malformed")
		}
	default:
		return fmt.Errorf("input content kind %q is invalid", i.Kind)
	}
	return nil
}

type DroppedRun struct {
	RunID string
	Input []InputContent
}

func (d DroppedRun) Validate() error {
	if err := protocol.ValidateRunID(d.RunID); err != nil {
		return fmt.Errorf("dropped run: %w", err)
	}
	for index, content := range d.Input {
		if err := content.Validate(); err != nil {
			return fmt.Errorf("dropped run input %d: %w", index+1, err)
		}
	}
	return nil
}

type RollbackResult struct {
	Session Session
	Dropped []DroppedRun
}

func (r RollbackResult) Validate() error {
	seen := make(map[string]struct{}, len(r.Dropped))
	for index, run := range r.Dropped {
		if err := run.Validate(); err != nil {
			return fmt.Errorf("rollback result dropped run %d: %w", index+1, err)
		}
		if _, duplicate := seen[run.RunID]; duplicate {
			return fmt.Errorf("rollback result repeats run %q", run.RunID)
		}
		seen[run.RunID] = struct{}{}
	}
	return nil
}

func (r RollbackResult) FirstOpeningDraft() (text string, images int) {
	for _, run := range r.Dropped {
		if len(run.Input) == 0 {
			continue
		}
		var parts []string
		for _, content := range run.Input {
			switch content.Kind {
			case protocol.ContentBlockText:
				parts = append(parts, content.Text)
			case protocol.ContentBlockImage:
				images++
			}
		}
		return strings.Join(parts, "\n\n"), images
	}
	return "", 0
}
