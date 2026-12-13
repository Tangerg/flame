package terminal

import (
	"context"
	"github.com/Tangerg/oolong/ui/core/grid"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/kit"
)

func presentUser(p blockPresentation, block conversation.Block) []grid.Drawable {
	body := block.Text
	if len(block.Attachments) > 0 {
		lines := make([]string, 0, len(block.Attachments))
		for _, item := range block.Attachments {
			lines = append(lines, "@"+item.Name+format.Separator+item.MimeType)
		}
		if body != "" {
			body += "\n\n"
		}
		body += strings.Join(lines, "\n")
	}
	speaker := p.Speaker
	if speaker == "" {
		speaker = selfSpeaker
	}
	return []grid.Drawable{newUserMessageBlock(p.Theme, speaker, body)}
}

func presentMarkdown(speaker string) func(blockPresentation, conversation.Block) []grid.Drawable {
	return func(p blockPresentation, block conversation.Block) []grid.Drawable {
		label := speaker
		if p.Speaker != "" {
			label = p.Speaker
		}
		message := newMarkdownBlock(p.Theme, p.Look, label, block.Kind)
		message.setSource(context.Background(), block.Text)
		rendered := []grid.Drawable{message}
		for _, image := range block.Images {
			if p.Image == nil {
				rendered = append(rendered, fallbackInlineImage(p.Theme, image))
				continue
			}
			rendered = append(rendered, p.Image(image))
		}
		return rendered
	}
}

func presentTool(p blockPresentation, block conversation.Block) []grid.Drawable {
	return []grid.Drawable{newToolBlock(p, block)}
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
