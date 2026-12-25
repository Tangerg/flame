package model

import (
	"errors"
	"slices"
)

// Use names whose work a model call does.
type Use string

const (
	// Interaction is the conversation itself.
	Interaction Use = "interaction"
	// Utility is background work on the model the user chose for it.
	Utility Use = "utility"
	// Independent is a plugin's own work on a model it names.
	Independent Use = "independent"
)

func (Use) JSONSchemaEnum() []string {
	return []string{string(Interaction), string(Utility), string(Independent)}
}

func (u Use) Validate() error {
	if !slices.Contains(u.JSONSchemaEnum(), string(u)) {
		return errors.New("model selection: unknown use")
	}
	return nil
}
