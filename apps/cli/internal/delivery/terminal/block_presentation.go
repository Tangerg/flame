package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

type blockPresentation struct {
	Theme   kit.Theme
	Look    markdown.Look
	Syntax  highlight.Renderer
	Speaker string
	// PromptMargin is the room around a prompt on its surface.
	PromptMargin int
	Image        func(conversation.InlineImage) grid.Drawable
}
