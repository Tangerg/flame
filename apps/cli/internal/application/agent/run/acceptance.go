package run

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type runAcceptanceReader interface {
	GetRunAcceptance(context.Context, protocol.GetRunAcceptanceRequest) (protocol.RunAcceptance, error)
}

func readRunAcceptance(ctx context.Context, source runAcceptanceReader, operation protocol.RunCommandOperation, key authoring.CommandID, guard authoring.ReplayGuard, policy mutation.ReplayPolicy) (protocol.RunAcceptance, error) {
	if err := context.Cause(ctx); err != nil {
		return protocol.RunAcceptance{}, err
	}
	if !policy.SameStore(guard) {
		return protocol.RunAcceptance{}, mutation.ErrReplayGuaranteeUnavailable
	}
	receipt, err := source.GetRunAcceptance(ctx, protocol.GetRunAcceptanceRequest{
		Namespace: guard.Namespace(), Key: string(key), Operation: operation,
	})
	if err != nil {
		return protocol.RunAcceptance{}, fmt.Errorf("%w: query run acceptance: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	return receipt, nil
}
