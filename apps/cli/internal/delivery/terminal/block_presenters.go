package terminal

import (
	"cmp"
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func presentUser(p blockPresentation, block conversation.Block) []grid.Drawable {
	speaker := p.Speaker
	if speaker == "" {
		speaker = selfSpeaker
	}
	prompt := newUserMessageBlock(p.Theme, speaker, block)
	if speaker == selfSpeaker {
		prompt.margin = p.PromptMargin
	}
	return []grid.Drawable{prompt}
}

func presentMarkdown(speaker string) func(blockPresentation, conversation.Block) []grid.Drawable {
	return func(p blockPresentation, block conversation.Block) []grid.Drawable {
		label := speaker
		if p.Speaker != "" {
			label = p.Speaker
		}
		message := newMarkdownBlock(p.Theme, p.Look, label, block.Kind)
		if block.Kind == conversation.BlockReasoning && block.Status == conversation.BlockStatusIncomplete {
			message.details = disclosureExpanded
		}
		message.setSource(context.Background(), block.Text)
		rendered := []grid.Drawable{message}
		for _, image := range block.Images {
			rendered = append(rendered, p.Image(image))
		}
		return rendered
	}
}

func presentQuestion(p blockPresentation, block conversation.Block) []grid.Drawable {
	if block.Question == nil {
		return nil
	}
	return []grid.Drawable{newQuestionBlock(p.Theme, *block.Question)}
}

func presentNotice(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{newNoteBlock(p.Theme, cmp.Or(block.Title, "Notice"), block.Text, p.Theme.Text)}
}

func presentFailure(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{presentError(p.Theme, block.Text)}
}
