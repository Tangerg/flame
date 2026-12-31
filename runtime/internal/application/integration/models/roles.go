package models

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type RoleStore interface {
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
	var store RoleStore
	var admit func(context.Context, flamemodel.Selection) error
	switch kind {
	case Utility:
		store, admit = c.utilityRole, func(ctx context.Context, selection flamemodel.Selection) error {
			return c.AdmitSelection(ctx, selection, modelref.Automated)
		}
	case Embedding:
		store, admit = c.embeddingRole, c.admitEmbedding
	default:
		return ErrUnknownRole
	}
	if next.Selection.Configured() {
		if err := admit(ctx, next.Selection); err != nil {
			return err
		}
	}
	if err := complete(ctx, func(ctx context.Context) (modelref.RoleSetting, error) {
		return store.Replace(ctx, next)
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Models})
	return nil
}
