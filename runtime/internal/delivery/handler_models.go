package delivery

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/jsonschema"
	"github.com/Tangerg/scope/models/catalog"
)

func selectionFromWire(value protocol.SessionModel) (flamemodel.Selection, error) {
	if value.Options != nil {
		schema, err := jsonschema.For[flamemodel.SelectionOptions]()
		if err != nil {
			return flamemodel.Selection{}, err
		}
		if err := schema.Validate(value.Options); err != nil {
			return flamemodel.Selection{}, protocol.NewFailure(protocol.ErrInvalidParams, "model options do not match the published schema", err)
		}
	}
	selection, err := flamemodel.NewWithReasoningEffort(value.Provider, value.Model, value.ReasoningEffort)
	if err != nil {
		return flamemodel.Selection{}, protocol.InvalidParameters(err)
	}
	if !selection.Configured() {
		return flamemodel.Selection{}, protocol.ErrInvalidParams
	}
	return selection, nil
}

func (s *Handler) ListModels(ctx context.Context, in protocol.ListModelsRequest) (*protocol.Page[protocol.ModelInfo], error) {
	models, err := s.models.ListModels(ctx, in.Provider)
	if err != nil {
		return nil, mapModelError(err)
	}
	schema, err := jsonschema.For[flamemodel.SelectionOptions]()
	if err != nil {
		return nil, err
	}
	var options map[string]any
	if err := json.Unmarshal(schema.JSON(), &options); err != nil {
		return nil, err
	}
	selected := s.sessions.DefaultModelSelection()
	out := make([]protocol.ModelInfo, 0, len(models.Models))
	search := strings.ToLower(in.Search)
	for _, model := range models.Models {
		if search != "" && !strings.Contains(strings.ToLower(model.ID), search) && !strings.Contains(strings.ToLower(model.DisplayName), search) {
			continue
		}
		presented := presentModel(in.Provider, model, models.Enabled, options)
		if !supports(presented.Capabilities, in.Capability) {
			continue
		}
		presented.Default = selected.Provider() == in.Provider && selected.Model() == model.ID
		out = append(out, presented)
	}
	return catalogPage(ctx, s, out, modelsList, in.PageQuery, []string{in.Provider, in.Capability, in.Search}, func(m protocol.ModelInfo) string { return m.Model })
}

func supports(c protocol.ModelCapabilities, capability string) bool {
	switch capability {
	case "":
		return true
	case "reasoning":
		return c.Reasoning
	case "tools":
		return c.Tools
	case "structured":
		return c.Structured
	default:
		return slices.Contains(c.Input, protocol.Modality(capability))
	}
}

func (s *Handler) GetModelRole(ctx context.Context, in protocol.GetModelRoleRequest) (*protocol.RoleModel, error) {
	setting, err := s.models.Role(ctx, modelapp.RoleKind(in.Role))
	if err != nil {
		return nil, mapModelError(err)
	}
	return presentModelRole(in.Role, setting), nil
}

func (s *Handler) commitModelRole(ctx context.Context, in protocol.RoleModel, outcome atomicOutcome) error {
	next := modelref.RoleSetting{Version: in.Version}
	if in.Model != nil {
		role, err := selectionFromWire(*in.Model)
		if err != nil {
			return err
		}
		if in.Role == protocol.RoleEmbedding && role.ReasoningEffort() != "" {
			return protocol.ErrInvalidParams
		}
		next.Selection = role
	}
	reply := atomicReply(outcome.complete, func(setting modelref.RoleSetting) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentModelRole(in.Role, setting))
	})
	err := s.models.SetRole(ctx, modelapp.RoleKind(in.Role), next, reply)
	if unavailable := modelSelectionProblem(err); unavailable != nil {
		return unavailable
	}
	return mapModelError(err)
}

func presentModelRole(kind protocol.ModelRole, setting modelref.RoleSetting) *protocol.RoleModel {
	result := &protocol.RoleModel{Role: kind, Version: setting.Version}
	if setting.Selection.Configured() {
		result.Model = new(presentSessionModel(setting.Selection))
	}
	return result
}

// modelSelectionProblem says why the selected model cannot be used, if another
// choice or a change to its provider helps.
func modelSelectionProblem(err error) error {
	refused, ok := errors.AsType[*modelapp.SelectionError](err)
	if !ok {
		return nil
	}
	provider := refused.Selection.Provider()
	var reason string
	switch {
	case errors.Is(refused, modelapp.ErrProviderDisabled):
		reason = provider + " is turned off"
	case errors.Is(refused, modelapp.ErrProviderUnconfigured):
		reason = provider + " has no API key"
	case errors.Is(refused, modelapp.ErrProviderBaseURLRequired):
		reason = provider + " has no base URL"
	case errors.Is(refused, modelapp.ErrProviderUnsupported), errors.Is(refused, plugin.ErrUnavailable):
		reason = "no enabled plugin offers " + provider
	case errors.Is(refused, modelapp.ErrProviderContract):
		reason = "the plugin that offers " + provider + " did not open the model"
	case errors.Is(refused, modelapp.ErrEmbeddingUnsupported):
		reason = provider + " has no embedding models"
	case errors.Is(refused, flamemodel.ErrUnsupported):
		reason = refused.Selection.Model() + " does not offer the reasoning effort " + refused.Selection.ReasoningEffort()
	default:
		return nil
	}
	return protocol.NewFailure(protocol.ErrModelUnavailable, reason, err)
}

func mapModelError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, modelapp.ErrProviderChanged) {
		return protocol.ErrSourceChanged
	}
	if errors.Is(err, modelapp.ErrProviderBaseURLRequired) || errors.Is(err, flamemodel.ErrEndpointOverride) {
		return protocol.ErrEndpointForbidden
	}
	if errors.Is(err, modelref.ErrRoleChanged) {
		return protocol.ErrVersionConflict
	}
	if errors.Is(err, modelapp.ErrUnknownRole) {
		return protocol.ErrInvalidParams
	}
	if errors.Is(err, modelapp.ErrModelDiscoveryFailed) {
		return protocol.NewFailure(protocol.ErrCatalogUnavailable, "the provider could not supply a valid model catalog; check its configuration and availability", err)
	}
	if errors.Is(err, modelapp.ErrProviderUnsupported) ||
		errors.Is(err, modelapp.ErrProviderUnconfigured) ||
		errors.Is(err, modelapp.ErrProviderUpdateRequired) ||
		flamemodel.IsInvalid(err) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return err
}

func presentModel(provider string, model catalog.Model, enabled bool, options map[string]any) protocol.ModelInfo {
	info := protocol.ModelInfo{
		Provider: provider, Model: model.ID, Name: cmp.Or(model.DisplayName, model.ID), Enabled: enabled, Deprecated: model.Deprecated,
		Capabilities: protocol.ModelCapabilities{
			Reasoning: model.Reasoning.Supported, Efforts: append([]string{}, model.Reasoning.Levels...), DefaultEffort: model.Reasoning.DefaultLevel,
			Input: presentModalities(model.Modalities.Input), Output: presentModalities(model.Modalities.Output),
			Tools: model.ToolCall, Structured: model.StructuredOutput,
		},
		Options: maps.Clone(options),
		Pricing: make([]protocol.PriceBand, 0, len(model.Pricing)),
	}
	if !enabled {
		info.UnavailableReason = "provider_disabled"
	}
	if !model.KnowledgeCutoff.IsZero() {
		info.KnowledgeCutoff = model.KnowledgeCutoff.Format(time.DateOnly)
	}
	limit := func(tokens int64) string {
		if tokens == 0 {
			return ""
		}
		return strconv.FormatInt(tokens, 10)
	}
	info.Limits = protocol.TokenLimits{Context: limit(model.Limits.ContextWindow), MaxInput: limit(model.Limits.MaxInputTokens), MaxOutput: limit(model.Limits.MaxOutputTokens)}
	price := func(value *float64) string {
		if value == nil {
			return ""
		}
		return strconv.FormatFloat(*value, 'f', -1, 64)
	}
	for _, band := range model.Pricing {
		info.Pricing = append(info.Pricing, protocol.PriceBand{
			AboveInput: strconv.FormatInt(band.Threshold, 10), Currency: "USD",
			Input: price(&band.InputPer1M), Output: price(&band.OutputPer1M),
			CacheRead: price(band.CacheReadPer1M), CacheWrite: price(band.CacheWritePer1M),
		})
	}
	return info
}

var modalities = wireVocabulary[catalog.Modality, protocol.Modality]{
	{catalog.ModalityText, protocol.ModalityText},
	{catalog.ModalityImage, protocol.ModalityImage},
	{catalog.ModalityAudio, protocol.ModalityAudio},
	{catalog.ModalityVideo, protocol.ModalityVideo},
	{catalog.ModalityPDF, protocol.ModalityPDF},
}

func presentModalities(in []catalog.Modality) []protocol.Modality {

	out := make([]protocol.Modality, len(in))
	for i, modality := range in {
		out[i] = modalities.mustWire(modality)
	}
	return out
}
