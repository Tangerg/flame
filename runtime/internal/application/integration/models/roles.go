package models

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type roleStore interface {
	Read(context.Context) (modelref.RoleSetting, error)
	Replace(context.Context, modelref.RoleSetting) (modelref.RoleSetting, error)
}

type RoleKind string

const (
	Utility   RoleKind = "utility"
	Embedding RoleKind = "embedding"
)

var ErrUnknownRole = errors.New("unknown model role")

func (c *Coordinator) Role(ctx context.Context, kind RoleKind) (modelref.RoleSetting, error) {
	switch kind {
	case Utility:
		return c.utilityRole.Read(ctx)
	case Embedding:
		return c.embeddingRole.Read(ctx)
	default:
		return modelref.RoleSetting{}, ErrUnknownRole
	}
}

func (c *Coordinator) SetRole(ctx context.Context, kind RoleKind, next modelref.RoleSetting, complete operation.Reply[modelref.RoleSetting]) error {
	var store roleStore
	var validate func(context.Context, flamemodel.Selection) error
	switch kind {
	case Utility:
		store, validate = c.utilityRole, c.validateUtilityRole
	case Embedding:
		store, validate = c.embeddingRole, c.validateEmbeddingRole
	default:
		return ErrUnknownRole
	}
	if next.Selection.Configured() {
		if err := validate(ctx, next.Selection); err != nil {
			return &SelectionError{Selection: next.Selection, Cause: err}
		}
	}
	if err := complete(ctx, func(tx context.Context) (modelref.RoleSetting, error) {
		return store.Replace(tx, next)
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Models})
	return nil
}

func (c *Coordinator) validateUtilityRole(ctx context.Context, role flamemodel.Selection) error {
	if _, _, err := c.configuredProvider(ctx, role.Provider()); err != nil {
		return err
	}
	if err := c.utilityValidator.ValidateChatModel(ctx, role); err != nil {
		return fmt.Errorf("models: utility model %q on %q: %w", role.Model(), role.Provider(), err)
	}
	return nil
}

func (c *Coordinator) validateEmbeddingRole(ctx context.Context, role flamemodel.Selection) error {
	meta, _, err := c.configuredProvider(ctx, role.Provider())
	if err != nil {
		return err
	}
	if !meta.Embedding().Supported() {
		return fmt.Errorf("%w: provider %q", ErrEmbeddingUnsupported, role.Provider())
	}
	if err := c.embeddingValidator.ValidateEmbeddingModel(ctx, role); err != nil {
		return fmt.Errorf("models: build embedding model %q on %q: %w", role.Model(), role.Provider(), err)
	}
	return nil
}
