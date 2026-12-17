package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

func presentUser(p blockPresentation, block conversation.Block) []grid.Drawable {
	speaker := p.Speaker
	if speaker == "" {
		speaker = selfSpeaker
	}
	return []grid.Drawable{newUserMessageBlock(p.Theme, p.Glyphs, speaker, block)}
}

func presentMarkdown(speaker string) func(blockPresentation, conversation.Block) []grid.Drawable {
	return func(p blockPresentation, block conversation.Block) []grid.Drawable {
		label := speaker
		if p.Speaker != "" {
			label = p.Speaker
		}
		message := newMarkdownBlock(p.Theme, p.Glyphs, p.Look, label, block.Kind)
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
	return []grid.Drawable{newQuestionBlock(p.Theme, p.Glyphs, *block.Question)}
}

func presentNotice(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{&kit.Entry{Theme: p.Theme, Label: "notice", Body: kit.NewParagraph(block.Text, p.Theme.Text)}}
}

func presentFailure(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{presentError(p.Theme, block.Text)}
}
