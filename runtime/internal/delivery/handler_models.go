package delivery

import (
	"context"
	"errors"
	"time"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/models/catalog"
)

func (s *Handler) ListModels(ctx context.Context, in protocol.ListModelsRequest) (*protocol.List[protocol.Model], error) {
	models, err := s.models.ListModels(ctx, in.Provider)
	if err != nil {
		return nil, mapModelError(err)
	}
	defaultSelection := s.sessions.DefaultModelSelection()
	out := make([]protocol.Model, 0, len(models))
	for _, model := range models {
		presented := presentModel(model)
		presented.Default = model.Provider() == defaultSelection.Provider() && model.ID() == defaultSelection.Model()
		out = append(out, presented)
	}
	return protocol.NewList(out), nil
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
		role, err := modelref.NewRole(in.Model.Provider, in.Model.Model)
		if err != nil || !role.Configured() {
			return outcome.settleRefusal(ctx, protocol.ErrInvalidParams)
		}
		next.Role = role
	}
	reply := atomicReply(outcome.complete, func(setting modelref.RoleSetting) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentModelRole(in.Role, setting))
	})
	err := s.models.SetRole(ctx, modelapp.RoleKind(in.Role), next, reply)
	if unavailable := modelSelectionProblem(err); unavailable != nil {
		return outcome.settleRefusal(ctx, unavailable)
	}
	return outcome.settleRefusal(ctx, mapModelError(err))
}

func presentModelRole(kind protocol.ModelRole, setting modelref.RoleSetting) *protocol.RoleModel {
	result := &protocol.RoleModel{Role: kind, Version: setting.Version}
	if setting.Role.Configured() {
		result.Model = &protocol.ModelChoice{Provider: setting.Role.Provider(), Model: setting.Role.Model()}
	}
	return result
}

func modelSelectionProblem(err error) error {
	if errors.Is(err, flamemodel.ErrUnsupported) || errors.Is(err, modelapp.ErrProviderUnsupported) || errors.Is(err, modelapp.ErrEmbeddingUnsupported) || errors.Is(err, modelapp.ErrProviderUnconfigured) {
		return protocol.NewFailure(protocol.ErrModelUnavailable, "the selected model, provider or options are unavailable", err)
	}
	return nil
}

func mapModelError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, modelref.ErrRoleChanged) {
		return protocol.ErrRevisionConflict
	}
	if errors.Is(err, modelapp.ErrUnknownRole) {
		return protocol.ErrInvalidParams
	}
	if errors.Is(err, modelapp.ErrModelDiscoveryFailed) {
		return protocol.NewFailure(protocol.ErrProviderError, "the provider could not supply a valid model catalog; check its configuration and availability", err)
	}
	if errors.Is(err, modelapp.ErrProviderUnsupported) ||
		errors.Is(err, modelapp.ErrProviderBaseURLRequired) ||
		errors.Is(err, flamemodel.ErrEndpointOverride) ||
		errors.Is(err, modelapp.ErrProviderUnconfigured) ||
		errors.Is(err, modelapp.ErrProviderUpdateRequired) ||
		flamemodel.IsInvalid(err) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return err
}

func presentModel(model modelapp.Model) protocol.Model {
	details := model.Details()
	if details == nil {
		return protocol.Model{ID: model.ID(), Provider: model.Provider()}
	}
	out := protocol.Model{
		ID:          model.ID(),
		Provider:    model.Provider(),
		DisplayName: details.DisplayName,
		Deprecated:  details.Deprecated,
		Capabilities: &protocol.ModelCapabilities{
			Reasoning:             details.Reasoning,
			ReasoningLevels:       details.ReasoningLevels,
			ReasoningDefaultLevel: details.ReasoningDefault,
			Multimodal:            details.Multimodal,
			InputModalities:       presentModalities(details.InputModalities),
			OutputModalities:      presentModalities(details.OutputModalities),
			ToolUse:               details.ToolUse,
			StructuredOutput:      details.StructuredOutput,
		},
	}
	if !details.TokenLimits.Unknown() {
		out.TokenLimits = &protocol.ModelTokenLimits{}
		if value, present := details.TokenLimits.ContextWindow(); present {
			out.TokenLimits.ContextWindow = &value
		}
		if value, present := details.TokenLimits.MaxInputTokens(); present {
			out.TokenLimits.MaxInputTokens = &value
		}
		if value, present := details.TokenLimits.MaxOutputTokens(); present {
			out.TokenLimits.MaxOutputTokens = &value
		}
	}
	if !details.KnowledgeCutoff.IsZero() {
		out.KnowledgeCutoff = details.KnowledgeCutoff.Format(time.DateOnly)
	}
	for _, band := range details.Pricing {
		out.Pricing = append(out.Pricing, protocol.ModelPriceBand{
			AboveInputTokens:              band.AboveInputTokens,
			InputUSDPerMillionTokens:      band.InputPerMillion,
			OutputUSDPerMillionTokens:     band.OutputPerMillion,
			CacheReadUSDPerMillionTokens:  band.CacheReadPerMillion,
			CacheWriteUSDPerMillionTokens: band.CacheWritePerMillion,
		})
	}
	return out
}

var modalities = wireVocabulary[catalog.Modality, protocol.Modality]{
	{catalog.ModalityText, protocol.ModalityText},
	{catalog.ModalityImage, protocol.ModalityImage},
	{catalog.ModalityAudio, protocol.ModalityAudio},
	{catalog.ModalityVideo, protocol.ModalityVideo},
	{catalog.ModalityPDF, protocol.ModalityPDF},
}

func presentModalities(in []catalog.Modality) []protocol.Modality {
	if len(in) == 0 {
		return nil
	}
	out := make([]protocol.Modality, len(in))
	for i, modality := range in {
		out[i] = modalities.mustWire(modality)
	}
	return out
}
