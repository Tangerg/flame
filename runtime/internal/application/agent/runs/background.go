package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

func (c *StartCommand) BindBackground(event project.BackgroundEvent, tools *tool.Restrictions, limit int64) (project.BackgroundSource, error) {
	if c.Actor == nil || !c.Actor.AllowsBackground() || c.Acceptance == nil || limit < 0 {
		return project.BackgroundSource{}, fmt.Errorf("%w: invalid background invocation", ErrInvalidStart)
	}
	if err := event.Validate(); err != nil {
		return project.BackgroundSource{}, err
	}
	if tools != nil {
		c.restrictedTools = tools
		c.Capabilities.ChildRuns = false
	}
	c.backgroundLimit = limit
	c.Actor = new(c.Actor.WithBackground(event))
	source, _ := c.Actor.Background()
	return source, nil
}
