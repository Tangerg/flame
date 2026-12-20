package terminal

import (
	"context"
	"fmt"
	"slices"
	"strconv"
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
		status: "loading model catalog", follows: followsTopic(protocol.TopicModels),
		read: func(ctx context.Context) (readerDocument, error) {
			models, err := o.service.ListModels(ctx)
			if err != nil && len(models) == 0 {
				return readerDocument{}, err
			}
			document := modelCatalogDocument(models)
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
			Title: title, Style: toolSectionCode,
			Text: strings.Join(modelCatalogLines(model), "\n"),
		})
	}
	return readerDocument{Title: modelsTitle, Detail: fmt.Sprintf("%d available", len(models)), Sections: sections}
}

func modelCatalogLines(model protocol.ModelInfo) []string {
	var lines []string
	if limits := modelTokenLimits(model); limits != "" {
		lines = append(lines, "tokens        "+limits)
	}
	if model.KnowledgeCutoff != "" {
		lines = append(lines, "knowledge     through "+model.KnowledgeCutoff)
	}
	lines = append(lines, modelCapabilityLines(model.Capabilities)...)
	for index, band := range model.Pricing {
		label := "pricing       "
		if index > 0 {
			label = "              "
		}
		lines = append(lines, label+modelPricingText(band))
	}
	return lines
}

func modelTokenLimits(model protocol.ModelInfo) string {
	var limits []string
	for _, limit := range []struct{ name, value string }{
		{"context", model.Limits.Context}, {"input", model.Limits.MaxInput}, {"output", model.Limits.MaxOutput},
	} {
		if limit.value == "" {
			continue
		}
		value := limit.value
		if tokens, err := strconv.ParseInt(value, 10, 64); err == nil {
			value = format.Thousands(tokens)
		}
		limits = append(limits, limit.name+" "+value)
	}
	return strings.Join(limits, format.Separator)
}

func modelCapabilityLines(capabilities protocol.ModelCapabilities) []string {
	var features []string
	if capabilities.Reasoning {
		reasoning := "reasoning"
		if len(capabilities.Efforts) > 0 {
			reasoning += " [" + strings.Join(capabilities.Efforts, ", ") + "]"
			if capabilities.DefaultEffort != "" {
				reasoning += " default " + capabilities.DefaultEffort
			}
		}
		features = append(features, reasoning)
	}
	if slices.Contains(capabilities.Input, protocol.ModalityImage) {
		features = append(features, "multimodal")
	}
	if capabilities.Tools {
		features = append(features, "tool use")
	}
	if capabilities.Structured {
		features = append(features, "structured output")
	}
	if len(features) == 0 {
		features = append(features, "none advertised")
	}
	lines := []string{"capabilities  " + strings.Join(features, format.Separator)}
	if len(capabilities.Input) > 0 {
		lines = append(lines, "input         "+joinModalities(capabilities.Input))
	}
	if len(capabilities.Output) > 0 {
		lines = append(lines, "output        "+joinModalities(capabilities.Output))
	}
	return lines
}

func joinModalities(modalities []protocol.Modality) string {
	values := make([]string, len(modalities))
	for index, modality := range modalities {
		values[index] = string(modality)
	}
	return strings.Join(values, ", ")
}

func modelPricingText(pricing protocol.PriceBand) string {
	var rates []string
	currency := pricing.Currency + " "
	if pricing.Currency == "USD" {
		currency = "$"
	}
	for _, rate := range []struct{ label, value string }{
		{"input", pricing.Input}, {"output", pricing.Output}, {"cache read", pricing.CacheRead}, {"cache write", pricing.CacheWrite},
	} {
		if rate.value != "" {
			rates = append(rates, rate.label+" "+currency+rate.value+"/M")
		}
	}
	text := strings.Join(rates, format.Separator)
	if pricing.AboveInput != "0" {
		text = "above " + pricing.AboveInput + " input tokens: " + text
	}
	return text
}
