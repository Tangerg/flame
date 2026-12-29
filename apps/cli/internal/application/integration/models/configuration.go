package models

import (
	"errors"
	"fmt"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type RoleKind string

const (
	UtilityRole   RoleKind = "utility"
	EmbeddingRole RoleKind = "embedding"
)

func (r RoleKind) Validate() error {
	if r != UtilityRole && r != EmbeddingRole {
		return fmt.Errorf("model role kind %q is invalid", r)
	}
	return nil
}

type roleMode uint8

const (
	runtimeDefaultRole roleMode = iota + 1
	disabledRole
	configuredRole
)

type Role struct {
	kind      RoleKind
	mode      roleMode
	selection flamemodel.Selection
}

func RuntimeDefaultUtilityRole() Role {
	return Role{kind: UtilityRole, mode: runtimeDefaultRole}
}

func DisabledEmbeddingRole() Role {
	return Role{kind: EmbeddingRole, mode: disabledRole}
}

func NewConfiguredRole(kind RoleKind, provider, model, effort string) (Role, error) {
	selection, err := flamemodel.NewWithReasoningEffort(provider, model, effort)
	if err != nil {
		return Role{}, fmt.Errorf("configured model role: %w", err)
	}
	role := Role{kind: kind, mode: configuredRole, selection: selection}
	if err := role.Validate(); err != nil {
		return Role{}, err
	}
	return role, nil
}

func (r Role) Validate() error {
	if err := r.kind.Validate(); err != nil {
		return err
	}
	switch r.mode {
	case runtimeDefaultRole, disabledRole:
	case configuredRole:
		if err := r.selection.ValidateExact(); err != nil {
			return fmt.Errorf("configured model role: %w", err)
		}
	default:
		return errors.New("model role mode is unknown")
	}
	return nil
}

func (r Role) Kind() RoleKind { return r.kind }

func (r Role) Configured() bool { return r.mode == configuredRole }

func (r Role) ProviderModel() (provider, model string, configured bool) {
	return r.selection.Provider(), r.selection.Model(), r.mode == configuredRole
}

func (r Role) Label() (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	switch r.mode {
	case runtimeDefaultRole:
		return "Runtime default", nil
	case disabledRole:
		return "disabled", nil
	case configuredRole:
		return r.selection.String(), nil
	default:
		panic("validated model role mode became unreachable")
	}
}

type Roles struct {
	Utility   Role
	Embedding Role
}

func (r Roles) Validate() error {
	if r.Utility.Kind() != UtilityRole || r.Embedding.Kind() != EmbeddingRole {
		return errors.New("model roles are assigned to the wrong slots")
	}
	if err := r.Utility.Validate(); err != nil {
		return fmt.Errorf("utility role: %w", err)
	}
	if err := r.Embedding.Validate(); err != nil {
		return fmt.Errorf("embedding role: %w", err)
	}
	return nil
}

func (r Role) ReasoningEffort() string { return r.selection.ReasoningEffort() }
