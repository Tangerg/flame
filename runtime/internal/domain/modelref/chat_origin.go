package modelref

import (
	"fmt"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

// ChatOrigin describes who initiated the work, independently of a model router's
// selection context. Scheduled runs also use the interaction routing context.
type ChatOrigin uint8

const (
	Automated ChatOrigin = iota
	DirectConversation
)

var ErrInteractiveOnly = fmt.Errorf("%w: this provider only supports interactive conversations", flamemodel.ErrUnsupported)

func (o ChatOrigin) Admit(interactiveOnly bool) error {
	if interactiveOnly && o != DirectConversation {
		return ErrInteractiveOnly
	}
	return nil
}
