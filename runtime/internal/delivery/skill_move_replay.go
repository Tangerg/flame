package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) replaySkillMove(ctx context.Context, in protocol.SetSkillStateRequest, call keyedCall) protocol.OperationResult {
	receipt := operation.ReplayClaim{Key: call.key, Fingerprint: call.fingerprint}
	payload, err := call.replay.InvokeRecoverable(ctx, call.key, call.fingerprint, call.admit, func(retained bool) error {
		if retained {
			return s.workspaceSkills.ResumeMove(ctx, receipt)
		}

		source, err := s.workspaceSkills.LibraryProvider(ctx)
		if err != nil {
			return err
		}
		provider, err := skillProvider(source)
		if err != nil {
			return err
		}
		if in.Provider != provider {
			return protocol.ErrSourceChanged
		}
		entries, err := s.workspaceSkills.Managed(ctx)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			item := presentManagedSkill(entry, provider)
			if item.ID != in.SkillID {
				continue
			}
			if item.Version != in.Version {
				return protocol.ErrSourceChanged
			}
			if item.State == in.State {
				return protocol.ErrWorkflowRefused
			}
			destination := skills.Lifecycle(in.State)
			updated := entry
			updated.Lifecycle = destination
			value := presentManagedSkill(updated, provider)
			result, err := encodeAtomicResult(call.method, &value)
			if err != nil {
				return err
			}
			return s.workspaceSkills.Move(ctx, source, entry, destination, receipt, result)
		}
		return protocol.ErrSourceChanged
	}, EncodeSkillMoveReceipt)
	return call.result(ctx, payload, err)
}

func EncodeSkillMoveReceipt(cause error) ([]byte, error) {
	switch {
	case errors.Is(cause, skills.ErrConflict), errors.Is(cause, skills.ErrNotFound), errors.Is(cause, plugin.ErrStale), errors.Is(cause, plugin.ErrUnavailable), errors.Is(cause, plugin.ErrDisabled):
		cause = protocol.ErrSourceChanged
	}
	return encodeAcknowledgement(cause)
}
