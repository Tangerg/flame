package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) replaySkillMove(ctx context.Context, in protocol.SetSkillStateRequest, call keyedCall) protocol.OperationResult {
	submission := call.workflow()
	payload, err := call.replay.InvokeRecoverable(ctx, call.key, call.fingerprint, call.admit, func(retained bool) error {
		if retained {
			return s.workspaceSkills.ResumeMove(call.dispatch(), submission.Receipt)
		}
		return s.workspaceSkills.Move(ctx, in.SkillID, in.Version, skills.Lifecycle(in.State), submission, func(entry skills.Entry) ([]byte, error) {
			value := presentManagedSkill(entry)
			return encodeAtomicResult(call.method, &value)
		})
	}, EncodeSkillMoveReceipt)
	return call.result(ctx, payload, err)
}

func EncodeSkillMoveReceipt(cause error) ([]byte, error) {
	switch {
	case errors.Is(cause, skills.ErrUnchanged):
		cause = protocol.InvalidParameters(cause)
	case errors.Is(cause, skills.ErrConflict), errors.Is(cause, skills.ErrNotFound):
		cause = protocol.ErrSourceChanged
	}
	return encodeAcknowledgement(cause)
}
