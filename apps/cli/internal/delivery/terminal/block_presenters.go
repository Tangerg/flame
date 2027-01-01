package terminal

import (
	"cmp"
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func presentUser(p blockPresentation, block conversation.Block) []grid.Drawable {
	speaker := cmp.Or(p.prompter, selfSpeaker)
	prompt := newUserMessageBlock(p.Theme, speaker, block)
	if speaker == selfSpeaker {
		prompt.margin = p.promptMargin
		if !p.still {
			prompt.details = disclosureCollapsed
		}
	}
	return []grid.Drawable{prompt}
}

func presentReply(p blockPresentation, block conversation.Block) []grid.Drawable {
	reply := newMarkdownBlock(p.Look)
	reply.Write(context.Background(), block.Text, false)
	rendered := []grid.Drawable{reply}
	for _, image := range block.Images {
		rendered = append(rendered, p.image(image))
	}
	return rendered
}

func presentQuestionRecord(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{newQuestionRecord(p.Theme, *block.Record)}
}

func presentNotice(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{newNoteBlock(p.Theme, cmp.Or(block.Title, "Notice"), block.Text, p.Theme.Text)}
}
