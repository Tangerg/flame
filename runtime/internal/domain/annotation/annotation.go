package annotation

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Subject struct {
	HistoryID string
	Digest    string
	SessionID identity.SessionID
	RunID     identity.RunID
	ItemID    identity.ItemID
}

type Entry struct {
	CommandID    string
	Author       string
	Position     framevalue.JSON
	SupersedesID string
	Source       extension.AnnotationSource
	Subject      Subject
	Content      framevalue.JSON
	CreatedAt    time.Time
}

var ErrConflict = errors.New("annotation: command already produced another observation")

func (e Entry) Validate() error {
	if e.CommandID == "" || e.Author == "" || e.SupersedesID == e.CommandID || e.Subject.HistoryID == "" || e.CreatedAt.IsZero() {
		return errors.New("annotation: evidence is incomplete")
	}
	if err := e.Source.Validate(); err != nil {
		return err
	}
	if _, err := framevalue.ParseDigest(e.Subject.Digest); err != nil {
		return err
	}
	return errors.Join(e.Subject.SessionID.Validate(), e.Subject.RunID.Validate(), e.Subject.ItemID.Validate(), e.Position.Validate(), e.Content.Validate(), instant.Validate(e.CreatedAt))
}
