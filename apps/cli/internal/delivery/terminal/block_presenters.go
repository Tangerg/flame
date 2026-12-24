package terminal

import (
	"cmp"
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func presentUser(p blockPresentation, block conversation.Block) []grid.Drawable {
	speaker := p.speaker
	if speaker == "" {
		speaker = selfSpeaker
	}
	prompt := newUserMessageBlock(p.theme, speaker, block)
	if speaker == selfSpeaker {
		prompt.margin = p.promptMargin
	}
	return []grid.Drawable{prompt}
}

func presentMarkdown(speaker string) func(blockPresentation, conversation.Block) []grid.Drawable {
	return func(p blockPresentation, block conversation.Block) []grid.Drawable {
		label := speaker
		if p.speaker != "" {
			label = p.speaker
		}
		message := newMarkdownBlock(p.theme, p.look, label, block.Kind)
		if block.Kind == conversation.BlockReasoning && block.Status == conversation.BlockStatusIncomplete {
			message.details = disclosureExpanded
		}
		message.setSource(context.Background(), block.Text)
		rendered := []grid.Drawable{message}
		for _, image := range block.Images {
			rendered = append(rendered, p.image(image))
		}
		return rendered
	}
}

func presentQuestion(p blockPresentation, block conversation.Block) []grid.Drawable {
	if block.Question == nil {
		return nil
	}
	return []grid.Drawable{newQuestionBlock(p.theme, *block.Question)}
}

func presentNotice(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{newNoteBlock(p.theme, cmp.Or(block.Title, "Notice"), block.Text, p.theme.Text)}
}

func presentFailure(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{presentError(p.theme, block.Text)}
}
