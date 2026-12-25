package modelref

import (
	"errors"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

var ErrRoleChanged = errors.New("model role version changed")

type RoleSetting struct {
	Selection flamemodel.Selection
	Version   string
	// Decided is false until a person chose a model for the role, or none.
	Decided bool
}
