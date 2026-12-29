package model

import (
	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const (
	MaximumProviderIdentityCharacters = 64
	MaximumIdentityCharacters         = 256
	MaximumReasoningEffortCharacters  = 32
)

var (
	ErrProviderIdentity        = errkind.New("model selection: invalid provider identity")
	ErrIdentity                = errkind.New("model selection: invalid model identity")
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

type Identity struct{ value string }

func NewIdentity(value string) (Identity, error) {
	if err := validateIdentity(value); err != nil {
		return Identity{}, err
	}
	return Identity{value: value}, nil
}

func (i Identity) String() string { return i.value }

type ReasoningEffortIdentity struct{ value string }

func (i ReasoningEffortIdentity) String() string { return i.value }

func ValidateProviderIdentity(value string) error {
	return validateText(value, MaximumProviderIdentityCharacters, ErrProviderIdentity)
}

func validateIdentity(value string) error {
	return validateText(value, MaximumIdentityCharacters, ErrIdentity)
}

func validateReasoningEffortIdentity(value string) error {
	return validateText(value, MaximumReasoningEffortCharacters, ErrReasoningEffortIdentity)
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
	if err := validateIdentity(model); err != nil {
		return err
	}
	if reasoningEffort != "" {
		return validateReasoningEffortIdentity(reasoningEffort)
	}
	return nil
}

func validateText(value string, maximumCharacters int, invalid *errkind.Kind) error {
	if err := identity.ValidateText(value, maximumCharacters); err != nil {
		return invalid.Wrap(err)
	}
	return nil
}
