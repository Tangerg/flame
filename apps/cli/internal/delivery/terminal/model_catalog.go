package terminal

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const modelsTitle = "Models"

func (o *runOptionScreens) ShowModels() {
	o.reader.show(o.modelsReaderQuery())
}

func (o *runOptionScreens) modelsReaderQuery() *readerQuery {
	return &readerQuery{
		subject: "the models", follows: followsTopic(protocol.TopicModels),
		read: func(ctx context.Context) (readerDocument, error) {
			catalog, err := o.service.ListModels(ctx)
			if err != nil && len(catalog.Models) == 0 {
				return readerDocument{}, err
			}
			document := modelCatalogDocument(catalog.Models)
			if err != nil {
				document.Detail += " · incomplete catalog"
				document.Sections = append([]toolSection{{
					Title: "Provider discovery failed", Style: toolSectionCode, Text: err.Error(),
				}}, document.Sections...)
			}
			return document, nil
		},
	}
}

func modelCatalogDocument(models []protocol.ModelInfo) readerDocument {
	if len(models) == 0 {
		return paragraphDocument(modelsTitle, "none available", []string{"The runtime did not advertise any models."})
	}
	sections := make([]toolSection, 0, len(models))
	for _, model := range models {
		title := model.Provider + "/" + model.Model
		if model.Name != "" && model.Name != model.Model {
			title += format.Separator + model.Name
		}
		if model.Deprecated {
			title += " · deprecated"
		}
		sections = append(sections, toolSection{
			Title: title, Style: toolSectionFacts, Facts: modelFacts(model),
		})
	}
	return readerDocument{Title: modelsTitle, Detail: fmt.Sprintf("%d available", len(models)), Sections: sections}
}

func modelFacts(model protocol.ModelInfo) []fact {
	capabilities := model.Capabilities
	var reasoning string
	if capabilities.Reasoning {
		reasoning = cmp.Or(strings.Join(capabilities.Efforts, ", "), "yes")
		if capabilities.DefaultEffort != "" {
			reasoning += " (default " + capabilities.DefaultEffort + ")"
		}
	}
	var supports []string
	for _, modality := range capabilities.Input {
		if modality != protocol.ModalityText {
			supports = append(supports, string(modality)+" input")
		}
	}
	for _, modality := range capabilities.Output {
		if modality != protocol.ModalityText {
			supports = append(supports, string(modality)+" output")
		}
	}
	if capabilities.Tools {
		supports = append(supports, "tools")
	}
	if capabilities.Structured {
		supports = append(supports, "structured output")
	}
	facts := []fact{
		{"Tokens", modelTokenLimits(model)},
		{"Reasoning", reasoning},
		{"Supports", strings.Join(supports, ", ")},
	}
	for index, band := range model.Pricing {
		label := ""
		if index == 0 {
			label = "Price"
		}
		facts = append(facts, fact{label, modelPricingText(band)})
	}
	return append(facts, fact{"Knowledge", model.KnowledgeCutoff})
}

func modelTokenLimits(model protocol.ModelInfo) string {
	var limits []string
	for _, limit := range []struct{ value, name string }{
		{model.Limits.Context, "context"}, {model.Limits.MaxInput, "input"}, {model.Limits.MaxOutput, "output"},
	} {
		if limit.value != "" {
			limits = append(limits, format.Digits(limit.value)+" "+limit.name)
		}
	}
	return strings.Join(limits, ", ")
}

func modelPricingText(pricing protocol.PriceBand) string {
	var rates []string
	for _, rate := range []struct{ value, label string }{
		{pricing.Input, "input"}, {pricing.Output, "output"}, {pricing.CacheRead, "cache read"}, {pricing.CacheWrite, "cache write"},
	} {
		if rate.value != "" {
			rates = append(rates, format.Rate(pricing.Currency, rate.value)+" "+rate.label)
		}
	}
	text := strings.Join(rates, ", ") + " per million tokens"
	if pricing.AboveInput != "0" {
		text += " above " + format.Digits(pricing.AboveInput) + " input tokens"
	}
	return text
}
