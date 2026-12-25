package terminal

import (
	"bytes"
	"context"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/dustin/go-humanize"
)

const maxInlineImagePixels = 32 << 20

type inlineImage struct {
	kit.Image
	data []byte
}

func (t *transcriptView) presentImage(image conversation.InlineImage) grid.Drawable {
	visual := kit.Image{Alt: inlineImageLabel(image), Theme: t.theme}
	cell, ok := t.media.runtime.Images().LiveCell()
	if !ok {
		return visual
	}
	visual.Cell = cell
	return &inlineImage{Image: visual, data: bytes.Clone(image.Data)}
}

func (t *transcriptView) prepareImage(id base.BlockID, pending *inlineImage) {
	entry := t.entries[id]
	label := pending.Alt
	data := pending.data
	pending.data = nil
	finish := func(err error) {
		if err != nil {
			entry.content = presentError(t.theme, fmt.Sprintf("%s: %v", label, err))
		}
		t.projectEntry(id)
	}
	set, err := t.media.runtime.PrepareImages(program.ImageBatch{
		Keys: []string{label},
		PNG:  func(context.Context, string) ([]byte, error) { return program.ImagePNG(data, maxInlineImagePixels) },
		Ready: func(images []program.PreparedImage, err error) {
			if err != nil {
				finish(err)
				return
			}
			result := images[0]
			pending.Of, pending.Placement = result.Resource, result.Placement
			finish(result.Err)
		},
	})
	if err != nil {
		finish(err)
		return
	}
	entry.images = set
}

func inlineImageLabel(image conversation.InlineImage) string {
	return fmt.Sprintf("@ %s (%s, %s)", image.Name, image.MIMEType, humanize.IBytes(uint64(len(image.Data))))
}
