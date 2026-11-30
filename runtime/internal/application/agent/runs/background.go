package runs

import (
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/background"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

func (c *StartCommand) BindBackground(event project.BackgroundEvent, limits *background.Restrictions, dedicatedWorkspace bool) error {
	if c.Actor == nil || !c.Actor.AllowsBackground() || c.Acceptance == nil {
		return fmt.Errorf("%w: background events require an authorized trigger and a command identity", ErrInvalidStart)
	}
	if err := event.Validate(); err != nil {
		return err
	}
	if limits != nil {
		if !dedicatedWorkspace {
			return fmt.Errorf("%w: restricted background work requires a new session and an explicit workspace", ErrInvalidStart)
		}
		tools, err := tool.NewRestrictions(limits.Tools)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidStart, err)
		}
		if limits.DirectChildren && !c.Capabilities.ChildRuns {
			return fmt.Errorf("%w: direct child runs require negotiated child run capability", ErrInvalidStart)
		}
		if limits.ExactModel {
			if err := c.ModelSelection.ValidateExact(); err != nil {
				return fmt.Errorf("%w: restricted background work requires an exact model: %w", ErrInvalidStart, err)
			}
		}
		c.Capabilities.ChildRuns = limits.DirectChildren
		c.restrictedTools = &tools
		c.exactModel = limits.ExactModel
	}
	c.Actor = new(c.Actor.WithBackground(event))
	return nil
}
