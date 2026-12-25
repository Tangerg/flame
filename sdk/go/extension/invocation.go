package extension

import (
	"errors"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const (
	Human             framecall.Origin = "human"
	Model             framecall.Origin = "model"
	Automatic         framecall.Origin = "automatic"
	ScopeCall                          = "call"
	ScopeInstallation                  = "installation"
	ScopeSession                       = "session"
)

func ValidateInvocation(invocation framecall.Invocation) error {
	if err := invocation.Validate(); err != nil {
		return err
	}
	return ValidateOrigin(invocation.Origin)
}

func ValidateOrigin(origin framecall.Origin) error {
	switch origin {
	case Human, Model, Automatic:
		return nil
	default:
		return errors.New("extension: unknown Flame invocation origin")
	}
}
