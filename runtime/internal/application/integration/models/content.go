package models

import (
	"cmp"
	"slices"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/samber/lo"
)

// UnsupportedInputError names a kind of content that a model does not read.
type UnsupportedInputError struct{ Content string }

func (e *UnsupportedInputError) Error() string {
	return "models: " + e.Content + " input is not supported"
}

// AdmitContent refuses content that the published facts of the model rule out. It
// leaves what Tools returned to ReadableResults.
func AdmitContent(selection flamemodel.Selection, profile modelprovider.Profile, messages []chat.Message) error {
	facts, published := profile.Model(selection.Model())
	if !published {
		return nil
	}
	for _, message := range messages {
		for _, part := range message.Parts {
			block, ok := part.Content()
			if !ok {
				continue
			}
			if kind := contentKind(block); !facts.Modalities.AcceptsInput(catalog.Modality(kind)) {
				return &UnsupportedInputError{Content: kind}
			}
		}
	}
	return nil
}

// The media that the APIs of models commonly read in the result of a Tool.
var resultMedia = map[media.Type]catalog.Modality{
	media.TopLevelImage.Type("png"):       catalog.ModalityImage,
	media.TopLevelImage.Type("jpeg"):      catalog.ModalityImage,
	media.TopLevelImage.Type("webp"):      catalog.ModalityImage,
	media.TopLevelApplication.Type("pdf"): catalog.ModalityPDF,
}

// ReadableResults describes the media in the results of Tools that the model does
// not read. A person can take an attachment back, but a result stays in the
// conversation and would make every later request fail.
func ReadableResults(selection flamemodel.Selection, profile modelprovider.Profile, messages []chat.Message) []chat.Message {
	facts, published := profile.Model(selection.Model())
	reads := func(value *media.Media) bool {
		modality, common := resultMedia[value.Type()]
		if !common || value.Source.Kind != media.SourceBytes {
			return false
		}
		return published && facts.Modalities.AcceptsInput(modality) || !published && modality == catalog.ModalityImage
	}
	return lo.Map(messages, func(message chat.Message, _ int) chat.Message {
		return flamemodel.ReplaceResultMedia(message, func(_ string, value *media.Media) (string, bool) {
			return flamemodel.DescribeMedia(value), !reads(value)
		})
	})
}

// contentKind is the modality of block, or its media type where none covers it.
func contentKind(block content.Block) string {
	if block.Media == nil {
		return string(catalog.ModalityText)
	}
	declared := block.Media.Type()
	switch {
	case declared == media.TopLevelApplication.Type("pdf"):
		return string(catalog.ModalityPDF)
	case slices.Contains([]media.TopLevelType{media.TopLevelImage, media.TopLevelAudio, media.TopLevelVideo}, declared.TopLevel()):
		return string(declared.TopLevel())
	default:
		return cmp.Or(string(declared), "undeclared")
	}
}
