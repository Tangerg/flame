package delivery

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/models/catalog"
)

func selectionFromWire(value protocol.SessionModel) (flamemodel.Selection, error) {
	selection, err := flamemodel.NewWithReasoningEffort(value.Provider, value.Model, value.ReasoningEffort)
	if err != nil {
		return flamemodel.Selection{}, protocol.InvalidParameters(err)
	}
	if !selection.Configured() {
		return flamemodel.Selection{}, protocol.ErrInvalidParams
	}
	return selection, nil
}

func (h *handler) ListModels(ctx context.Context, in protocol.ListModelsRequest) (*protocol.Page[protocol.ModelInfo], error) {
	listed, err := h.Models.ListModels(ctx, in.Provider)
	if err != nil {
		return nil, wireModelError(err)
	}
	selected := h.Sessions.DefaultModelSelection()
	out := make([]protocol.ModelInfo, 0, len(listed.Models))
	search := strings.ToLower(in.Search)
	for _, model := range listed.Models {
		if search != "" && !strings.Contains(strings.ToLower(model.ID), search) && !strings.Contains(strings.ToLower(model.DisplayName), search) {
			continue
		}
		presented := presentModel(in.Provider, model, listed.Enabled)
		if !supports(presented.Capabilities, in.Capability) {
			continue
		}
		presented.Default = selected.Provider() == in.Provider && selected.Model() == model.ID
		out = append(out, presented)
	}
	return catalogPage(ctx, h, out, modelsList, in.PageQuery, []string{in.Provider, in.Capability, in.Search}, func(m protocol.ModelInfo) string { return m.Model })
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

func (h *handler) GetModelRole(ctx context.Context, in protocol.GetModelRoleRequest) (*protocol.RoleModel, error) {
	setting, err := h.Models.Role(ctx, models.RoleKind(in.Role))
	if err != nil {
		return nil, wireModelError(err)
	}
	return presentModelRole(in.Role, setting), nil
}

func (h *handler) commitModelRole(ctx context.Context, in protocol.RoleModel, outcome atomicOutcome) error {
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
	err := h.Models.SetRole(ctx, models.RoleKind(in.Role), next, reply)
	if unavailable, known := modelSelectionFailure(err); known {
		return unavailable
	}
	return wireModelError(err)
}

func presentModelRole(kind protocol.ModelRole, setting modelref.RoleSetting) *protocol.RoleModel {
	result := &protocol.RoleModel{Role: kind, Version: setting.Version}
	if setting.Selection.Configured() {
		result.Model = new(presentSessionModel(setting.Selection))
	}
	return result
}

// modelSelectionFailure says why the selected model cannot be used, if another
// choice or a change to its provider helps.
func modelSelectionFailure(err error) (protocol.Failure, bool) {
	refused, ok := errors.AsType[*models.SelectionError](err)
	if !ok || refused.Reason() == "" {
		return nil, false
	}
	kind := protocol.ErrModelUnavailable
	if errors.Is(refused, plugin.ErrUnavailable) && !errors.Is(refused, models.ErrProviderUnsupported) {
		kind = protocol.ErrPluginUnavailable
	}
	return protocol.NewFailure(kind, refused.Reason(), err), true
}

func wireModelError(err error) error {
	switch {
	case errors.Is(err, models.ErrProviderChanged):
		return protocol.ErrSourceChanged
	case errors.Is(err, modelref.ErrRoleChanged):
		return protocol.ErrVersionConflict
	case errors.Is(err, models.ErrUnknownRole):
		return protocol.ErrInvalidParams
	case errors.Is(err, plugin.ErrUnavailable):
		return err
	case errors.Is(err, models.ErrModelDiscoveryFailed):
		return protocol.NewFailure(protocol.ErrCatalogUnavailable, "the provider could not supply a valid model catalog; check its configuration and availability", err)
	case errors.Is(err, models.ErrProviderUnsupported), errors.Is(err, models.ErrProviderUpdateRequired),
		errors.Is(err, modelprovider.ErrKeyRequired), errors.Is(err, modelprovider.ErrEndpointRequired), errors.Is(err, flamemodel.ErrEndpointOverride),
		flamemodel.IsInvalid(err):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	default:
		return err
	}
}

func presentModel(provider string, model catalog.Model, enabled bool) protocol.ModelInfo {
	info := protocol.ModelInfo{
		Provider: provider, Model: model.ID, Name: cmp.Or(model.DisplayName, model.ID), Enabled: enabled, Deprecated: model.Deprecated,
		Capabilities: protocol.ModelCapabilities{
			Reasoning: model.Reasoning.Supported, Efforts: append([]string{}, model.Reasoning.Levels...), DefaultEffort: model.Reasoning.DefaultLevel,
			Input: presentModalities(model.Modalities.Input), Output: presentModalities(model.Modalities.Output),
			Tools: model.ToolCall, Structured: model.StructuredOutput,
		},
		Pricing: make([]protocol.PriceBand, 0, len(model.Pricing)),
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
