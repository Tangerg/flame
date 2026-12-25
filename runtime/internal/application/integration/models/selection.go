package models

import (
	"context"
	"fmt"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
)

type Selector interface {
	SelectModel(context.Context, SelectionInput) (flamemodel.Selection, error)
}

type SelectionInput struct {
	Context  flamemodel.SelectionContext
	Proposed flamemodel.Selection
	Request  *chat.Request
}

// SelectionError names the model that could not be used.
type SelectionError struct {
	Selection flamemodel.Selection
	Cause     error
}

func (e *SelectionError) Error() string {
	return fmt.Sprintf("model %s is not usable: %v", e.Selection, e.Cause)
}

func (e *SelectionError) Unwrap() error { return e.Cause }
