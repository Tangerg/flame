package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// blockPresentation is how conversation blocks look where they are shown.
type blockPresentation struct {
	terminalAppearance
	look     markdown.Look
	prompter string
	// promptMargin is the room around a prompt on its surface.
	promptMargin int
	// still shows every prompt whole, because nothing unfolds there.
	still bool
	image func(conversation.InlineImage) grid.Drawable
}
