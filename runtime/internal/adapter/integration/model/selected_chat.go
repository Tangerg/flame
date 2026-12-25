package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/samber/lo"
)

type SelectedChat struct {
	admission catalogAdmission
	resolved  ResolvedChat
	limits    modelref.TokenLimits
}

func NewSelectedChat(selection flamemodel.Selection, resolved ResolvedChat) (SelectedChat, error) {
	if err := selection.ValidateExact(); err != nil {
		return SelectedChat{}, err
	}
	if lo.IsNil(resolved.Model()) {
		return SelectedChat{}, errors.New("model: resolved model is required")
	}
	admission, err := newCatalogAdmission(selection, resolved.metadata)
	if err != nil {
		return SelectedChat{}, err
	}
	var limits modelref.TokenLimits
	if resolved.metadata != nil {
		limits, err = catalogTokenLimits(*resolved.metadata)
		if err != nil {
			return SelectedChat{}, err
		}
	}
	return SelectedChat{admission: admission, resolved: resolved, limits: limits}, nil
}

func (m SelectedChat) Selection() flamemodel.Selection   { return m.admission.Selection() }
func (m SelectedChat) Model() chat.Model                 { return m.resolved.Model() }
func (m SelectedChat) TokenLimits() modelref.TokenLimits { return m.limits }
func (m SelectedChat) Capture() (ProviderCapture, bool)  { return m.resolved.Capture() }
func (m SelectedChat) Close(ctx context.Context) error   { return m.resolved.Close(ctx) }

func (m SelectedChat) InputTokenCounter() (InputTokenCounter, bool) {
	return m.resolved.InputTokenCounter()
}

func (m SelectedChat) PrepareRequest(request *chat.Request) (*chat.Request, error) {
	if request == nil {
		return nil, errors.New("model: request is required")
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	if err := m.Selection().ValidateExact(); err != nil {
		return nil, err
	}
	if request.Options.Model != "" && request.Options.Model != m.Selection().Model() {
		return nil, errors.New("model: request cannot replace selected model")
	}
	effort := chat.ReasoningEffort(m.Selection().ReasoningEffort())
	if request.Options.ReasoningEffort != "" && request.Options.ReasoningEffort != effort {
		return nil, errors.New("model: request cannot replace selected reasoning effort")
	}
	prepared := request.Clone()
	prepared.Options.ReasoningEffort = effort
	return prepared, nil
}

func (m SelectedChat) AdmitInput(request *chat.Request) error {
	if request == nil {
		return errors.New("model: final request is required")
	}
	if err := request.Validate(); err != nil {
		return err
	}
	if err := m.Selection().ValidateExact(); err != nil {
		return err
	}
	if err := m.admission.AdmitInput(request.Messages); err != nil {
		return err
	}
	if request.Options.Model != "" && request.Options.Model != m.Selection().Model() {
		return errors.New("model: request cannot replace selected model")
	}
	return nil
}

func (m SelectedChat) AdmitRequest(ctx context.Context, request *chat.Request) error {
	if err := m.AdmitInput(request); err != nil {
		return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
	}
	reservation := modelref.OutputReservation{}
	if request.Options.MaxOutputTokens != nil {
		var err error
		reservation, err = modelref.NewOutputReservation(*request.Options.MaxOutputTokens)
		if err != nil {
			return err
		}
	}
	ceiling, known, err := m.limits.InputCeiling(reservation)
	if err != nil {
		return err
	}
	if !known {
		return nil
	}
	measurement := "estimated input"
	var count int64
	if counter, found := m.InputTokenCounter(); found {
		measurement = "provider input"
		count, err = counter.CountInputTokens(ctx, request.Clone())
		if err != nil {
			return fmt.Errorf("model: count selected provider input: %w", err)
		}
		if count <= 0 {
			return errors.New("model: selected provider returned a non-positive input count")
		}
	} else {
		estimated, err := flamemodel.EstimateRequestTokens(request)
		if err != nil {
			return err
		}
		count = int64(estimated)
	}
	if count > ceiling {
		return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: fmt.Errorf("model: %s requires %d tokens; selected model permits %d after output reservation", measurement, count, ceiling)}
	}
	return nil
}
