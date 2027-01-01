package plugin

import (
	"errors"
	"strings"

	frame "github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// ToolFailure states how a failed model Tool call ended. The model reads the
// error as a definite failure. Only a Tool with effects can leave its outcome
// unknown, and only through an error that asserts frame.ErrOutcomeUnknown,
// because an unknown outcome ends the whole Run tree as lost. A cancellation
// asserts nothing, and an Unconfirmed tells the model what it has to check.
func ToolFailure(effect toolcontract.Effect, err error) error {
	if err == nil {
		return nil
	}
	_, ended := errors.AsType[*Unconfirmed](err)
	if !ended && effect != toolcontract.EffectSafe && errors.Is(err, frame.ErrOutcomeUnknown) {
		return err
	}
	return endedFailure(err)
}

func inputFailure(err error) error {
	if rejection, public := toolcontract.ClassifyInputRejection(err); public {
		return toolFailure(toolcontract.FailureKindRejected, rejection.Message(), err)
	}
	return endedFailure(err)
}

func endedFailure(err error) error {
	if _, known := toolcontract.ClassifyFailure(err); known {
		return err
	}
	if refusal, refused := frame.RefusalOf(err); refused {
		kind := toolcontract.FailureKindRejected
		if refusal.Code == FailedCode {
			kind = toolcontract.FailureKindFailed
		}
		return toolFailure(kind, refusal.Message, err)
	}
	message := err.Error()
	if partial, known := toolcontract.ClassifyCallError(err); known {
		if done, textual := partial.Evidence().Text(); textual && done != "" {
			message += "\nDone before the error: " + done
		}
	}
	return toolFailure(toolcontract.FailureKindFailed, message, err)
}

// Scope rejects a failure whose text is not valid UTF-8, which would leave an
// ended call unknown.
func toolFailure(kind toolcontract.FailureKind, message string, cause error) error {
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: kind, Output: toolcontract.NewTextOutput(strings.ToValidUTF8(message, "\uFFFD")), Cause: cause})
	if err != nil {
		return errors.Join(cause, err)
	}
	return failure
}
