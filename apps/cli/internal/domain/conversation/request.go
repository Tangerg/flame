package conversation

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (d DeleteSession) Validate() error {
	if d.Version == "" || d.HistoryID == "" {
		return errors.New("delete session: missing reviewed version or history")
	}
	var problems []error
	if d.CommandID != "" {
		if err := d.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := protocol.ValidateSessionID(d.SessionID); err != nil {
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
