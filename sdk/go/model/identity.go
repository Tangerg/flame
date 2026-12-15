package model

import (
	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const (
	MaximumProviderIdentityCharacters = 64
	MaximumModelIdentityCharacters    = 256
	MaximumReasoningEffortCharacters  = 32
)

var (
	ErrProviderIdentity        = errkind.New("model selection: invalid provider identity")
	ErrModelIdentity           = errkind.New("model selection: invalid model identity")
	ErrReasoningEffortIdentity = errkind.New("model selection: invalid reasoning effort identity")
)

type ProviderIdentity struct{ value string }

func NewProviderIdentity(value string) (ProviderIdentity, error) {
	if err := ValidateProviderIdentity(value); err != nil {
		return ProviderIdentity{}, err
	}
	return ProviderIdentity{value: value}, nil
}

func (i ProviderIdentity) String() string { return i.value }

type ModelIdentity struct{ value string }

func NewModelIdentity(value string) (ModelIdentity, error) {
	if err := validateModelIdentity(value); err != nil {
		return ModelIdentity{}, err
	}
	return ModelIdentity{value: value}, nil
}

func (i ModelIdentity) String() string { return i.value }

type ReasoningEffortIdentity struct{ value string }

func NewReasoningEffortIdentity(value string) (ReasoningEffortIdentity, error) {
	if err := validateReasoningEffortIdentity(value); err != nil {
		return ReasoningEffortIdentity{}, err
	}
	return ReasoningEffortIdentity{value: value}, nil
}

func (i ReasoningEffortIdentity) String() string { return i.value }

func ValidateProviderIdentity(value string) error {
	return validateIdentity(value, MaximumProviderIdentityCharacters, ErrProviderIdentity)
}

func validateModelIdentity(value string) error {
	return validateIdentity(value, MaximumModelIdentityCharacters, ErrModelIdentity)
}

func validateReasoningEffortIdentity(value string) error {
	return validateIdentity(value, MaximumReasoningEffortCharacters, ErrReasoningEffortIdentity)
}

func ValidateSelection(provider, model, reasoningEffort string) error {
	if (provider == "") != (model == "") {
		return ErrIncomplete
	}
	if model == "" && reasoningEffort != "" {
		return ErrReasoningEffortWithoutModel
	}
	if model == "" {
		return nil
	}
	if err := ValidateProviderIdentity(provider); err != nil {
		return err
	}
	if err := validateModelIdentity(model); err != nil {
		return err
	}
	if reasoningEffort != "" {
		return validateReasoningEffortIdentity(reasoningEffort)
	}
	return nil
}

func validateIdentity(value string, maximumCharacters int, identityError *errkind.Kind) error {
	if err := identity.ValidateText(value, maximumCharacters); err != nil {
		return identityError.Wrap(err)
	}
	return nil
}
