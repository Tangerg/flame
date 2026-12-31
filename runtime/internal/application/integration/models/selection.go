package models

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
	"github.com/Tangerg/scope/models/catalog"
)

type Selector interface {
	SelectModel(context.Context, SelectionInput) (flamemodel.Selection, error)
}

type SelectionInput struct {
	Use      flamemodel.Use
	Proposed flamemodel.Selection
	Request  *chat.Request
}

// UnsupportedInputError names a kind of content that a model does not read.
type UnsupportedInputError struct{ Content string }

func (e *UnsupportedInputError) Error() string {
	return "models: " + e.Content + " input is not supported"
}

// SelectionError names the model that could not be used.
type SelectionError struct {
	Selection flamemodel.Selection
	Cause     error
}

func (e *SelectionError) Error() string {
	return fmt.Sprintf("model %s is not usable: %s", e.Selection, cmp.Or(e.Reason(), e.Cause.Error()))
}

func (e *SelectionError) Unwrap() error { return e.Cause }

// Reason tells a person what to change about the model or its provider. It is
// empty when the cause is about neither.
func (e *SelectionError) Reason() string {
	name := e.Selection.Provider()
	switch {
	case errors.Is(e.Cause, ErrProviderChanged):
		return "the plugin serving " + name + " changed before dispatch"
	case errors.Is(e.Cause, ErrProviderDisabled):
		return name + " is turned off"
	case errors.Is(e.Cause, provider.ErrCredentialDestination):
		return "the managed key of " + name + " is meant for another plugin or base URL"
	case errors.Is(e.Cause, modelprovider.ErrKeyRequired):
		return name + " has no API key"
	case errors.Is(e.Cause, modelprovider.ErrEndpointRequired):
		return name + " has no base URL"
	case errors.Is(e.Cause, flamemodel.ErrEndpointOverride):
		return "the base URL of " + name + " is not allowed"
	case errors.Is(e.Cause, ErrProviderUnsupported):
		return "no enabled plugin serves " + name
	case errors.Is(e.Cause, ErrEmbeddingUnsupported):
		return name + " has no embedding models"
	case errors.Is(e.Cause, modelref.ErrInteractiveOnly):
		return name + " only supports interactive conversations"
	case errors.Is(e.Cause, modelprovider.ErrUnlistedModel):
		return e.Selection.Model() + " is not in the catalog of " + name
	case errors.Is(e.Cause, flamemodel.ErrUnsupported):
		return e.Selection.Model() + " does not offer the reasoning effort " + e.Selection.ReasoningEffort()
	}
	if unsupported, known := errors.AsType[*UnsupportedInputError](e.Cause); known {
		return e.Selection.Model() + " does not accept " + unsupported.Content + " input"
	}
	if unavailable, known := errors.AsType[*plugin.UnavailableError](e.Cause); known {
		return unavailable.Reason()
	}
	return ""
}

// AdmitSelection refuses a chat model that no request could use now.
func (c *Coordinator) AdmitSelection(ctx context.Context, selection flamemodel.Selection, origin modelref.ChatOrigin) error {
	return c.admit(ctx, selection, func(profile modelprovider.Profile) error {
		if err := origin.Admit(profile.InteractiveOnly); err != nil {
			return err
		}
		return AdmitChat(selection, profile)
	})
}

func (c *Coordinator) admitEmbedding(ctx context.Context, selection flamemodel.Selection) error {
	return c.admit(ctx, selection, func(profile modelprovider.Profile) error {
		if profile.Embedding == nil {
			return ErrEmbeddingUnsupported
		}
		return nil
	})
}

func (c *Coordinator) admit(ctx context.Context, selection flamemodel.Selection, offered func(modelprovider.Profile) error) error {
	if err := selection.ValidateExact(); err != nil {
		return err
	}
	entry, profile, err := c.active(ctx, selection.Provider())
	if err == nil {
		_, err = profile.Reach(entry)
	}
	if err == nil {
		err = offered(profile.Profile)
	}
	if err != nil {
		return &SelectionError{Selection: selection, Cause: err}
	}
	return nil
}

// AdmitChat refuses unlisted models in a closed catalog and any reasoning effort that the published facts of the model
// rule out. An endpoint can offer private models that nobody publishes facts about.
func AdmitChat(selection flamemodel.Selection, profile modelprovider.Profile) error {
	effort := selection.ReasoningEffort()
	facts, err := profile.ChatModel(selection.Model())
	if err != nil {
		return err
	}
	if effort == "" || facts == nil || facts.Reasoning.Supported && slices.Contains(facts.Reasoning.Levels, effort) {
		return nil
	}
	return fmt.Errorf("%w: reasoning effort %q (available: %v)", flamemodel.ErrUnsupported, effort, facts.Reasoning.Levels)
}

// AdmitContent refuses content that the published facts of the model rule out.
func AdmitContent(selection flamemodel.Selection, profile modelprovider.Profile, messages []chat.Message) error {
	facts, published := profile.Model(selection.Model())
	if !published {
		return nil
	}
	for _, message := range messages {
		for _, part := range message.Parts {
			for _, block := range partContent(part) {
				if kind := contentKind(block); !facts.Modalities.AcceptsInput(catalog.Modality(kind)) {
					return &UnsupportedInputError{Content: kind}
				}
			}
		}
	}
	return nil
}

func partContent(part chat.Part) []content.Block {
	if part.ToolResult != nil {
		return part.ToolResult.Output.Content
	}
	if block, ok := part.Content(); ok {
		return []content.Block{block}
	}
	return nil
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
