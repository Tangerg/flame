package run

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
)

type ModelCallPurpose uint8

const (
	ModelConversation ModelCallPurpose = iota + 1
	ModelIndependent
)

func (p ModelCallPurpose) Validate() error {
	if p != ModelConversation && p != ModelIndependent {
		return fmt.Errorf("run: invalid model call purpose %d", p)
	}
	return nil
}

func (p ModelCallPurpose) ContextTokens(endpoint modelref.EndpointObservation) int64 {
	if p == ModelConversation {
		if reported := endpoint.ReportedUsage(); reported != nil {
			return reported.InputTokens
		}
	}
	return 0
}

func (p ModelCallPurpose) String() string {
	switch p {
	case ModelConversation:
		return "conversation"
	case ModelIndependent:
		return "independent"
	default:
		return ""
	}
}

func ParseModelCallPurpose(value string) (ModelCallPurpose, error) {
	switch value {
	case ModelConversation.String():
		return ModelConversation, nil
	case ModelIndependent.String():
		return ModelIndependent, nil
	default:
		return 0, fmt.Errorf("run: invalid model call purpose %q", value)
	}
}
