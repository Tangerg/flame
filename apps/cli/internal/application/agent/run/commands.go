package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Commands start a Run or give it input. Their caller keeps the identity of
// each command.
type Commands interface {
	StartRun(authoring.StartRun) mutation.Delivery[protocol.RunAdmission]
	// RespondRun without decisions can only settle an earlier command.
	RespondRun(conversation.InterruptDecisions) mutation.Delivery[protocol.RunAdmission]
	SteerRun(authoring.SteerRun) mutation.Delivery[protocol.RunAdmission]
}

func Start(ctx context.Context, runtime Commands, start workbench.PendingStart) (protocol.RunAdmission, error) {
	return begin(ctx, runtime.StartRun(start.Request()), start.Command)
}

// WithdrawStart keeps a prompt from starting unless its Run already exists.
func WithdrawStart(ctx context.Context, runtime Commands, start workbench.PendingStart) (protocol.RunAdmission, error) {
	return admitted(runtime.StartRun(start.Request()).Withdraw(ctx, start.Command))
}

func Answer(ctx context.Context, runtime Commands, command mutation.Command, decisions conversation.InterruptDecisions) (protocol.RunAdmission, error) {
	return begin(ctx, runtime.RespondRun(decisions), command)
}

// WithdrawAnswers keeps answers from reaching the Run unless it already has
// them.
func WithdrawAnswers(ctx context.Context, runtime Commands, answers workbench.PendingAnswers) (protocol.RunAdmission, error) {
	return admitted(runtime.RespondRun(nil).Withdraw(ctx, answers.Command))
}

func Steer(ctx context.Context, runtime Commands, steer workbench.PendingSteer) (protocol.RunAdmission, error) {
	return begin(ctx, runtime.SteerRun(steer.Request()), steer.Command)
}

// WithdrawSteer closes the original command when the Session is gone.
func WithdrawSteer(ctx context.Context, runtime Commands, steer workbench.PendingSteer) (protocol.RunAdmission, error) {
	return admitted(runtime.SteerRun(steer.Request()).Withdraw(ctx, steer.Command))
}

// ResumeSteer goes on with a message that an earlier visit sent.
func ResumeSteer(ctx context.Context, runtime Commands, steer workbench.PendingSteer) (protocol.RunAdmission, error) {
	delivery := runtime.SteerRun(steer.Request())
	return pursue(ctx, delivery, steer.Command, delivery.Resume)
}

func begin(ctx context.Context, delivery mutation.Delivery[protocol.RunAdmission], command mutation.Command) (protocol.RunAdmission, error) {
	return pursue(ctx, delivery, command, delivery.Begin)
}

// pursue stays with a command until the Runtime has decided, however long it is
// away. An unknown result can only be resolved with the original key. Attaching
// to whichever root happens to be current would claim someone else's command.
func pursue(ctx context.Context, delivery mutation.Delivery[protocol.RunAdmission], command mutation.Command, attempt func(context.Context, mutation.Command) (protocol.RunAdmission, error)) (protocol.RunAdmission, error) {
	found, err := retry.UntilReached(func(ctx context.Context) (protocol.RunAdmission, error) {
		send := attempt
		attempt = delivery.Resume
		return send(ctx, command)
	})(ctx)
	if errors.Is(err, mutation.ErrOutcomeUnknown) && ctx.Err() == nil {
		cause := err
		found, err = retry.UntilReached(func(ctx context.Context) (protocol.RunAdmission, error) {
			return delivery.Withdraw(ctx, command)
		})(ctx)
		if errors.Is(err, mutation.ErrNotAccepted) {
			// Its uncertainty is settled now, so only the words remain.
			err = fmt.Errorf("%w: %v", mutation.ErrNotAccepted, cause)
		}
	}
	return admitted(found, err)
}

// An accepted Run command stays on record. Only a refusal expires.
func admitted(found protocol.RunAdmission, err error) (protocol.RunAdmission, error) {
	if errors.Is(err, mutation.ErrForgotten) {
		err = mutation.ErrNotAccepted
	}
	return found, err
}
