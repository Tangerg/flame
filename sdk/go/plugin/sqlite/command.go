// Package sqlite keeps the commands of a plugin and how they ended in the
// plugin's own database, next to the data that they change.
package sqlite

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// CommandPlan is how a command ends and the write that goes with it. A write
// error cannot become a refusal.
type CommandPlan[R any] struct {
	reply pluginsdk.EncodedReply[R]
	apply func(context.Context) error
}

// NewCommandPlan ends a command with result. The database keeps the result and
// what apply writes together or not at all. A nil apply writes nothing.
func NewCommandPlan[R any](result R, apply func(context.Context) error) (CommandPlan[R], error) {
	reply, err := pluginsdk.EncodeReply(result, nil)
	return CommandPlan[R]{reply: reply, apply: apply}, err
}

// NewFailurePlan ends a command without a result, as pluginsdk.EncodeReply
// states for its error.
func NewFailurePlan[R any](end error, apply func(context.Context) error) (CommandPlan[R], error) {
	if end == nil {
		return CommandPlan[R]{}, errors.New("managed plugin: a failed command requires its error")
	}
	var zero R
	reply, err := pluginsdk.EncodeReply(zero, end)
	return CommandPlan[R]{reply: reply, apply: apply}, err
}

// Invoke decides a command and applies it in one transaction with its receipt,
// so a command that was interrupted or failed never took effect.
func Invoke[R any](ctx context.Context, db framesqlite.Database, command frame.Invocation, classify pluginsdk.Classifier, prepare func(context.Context) (CommandPlan[R], error)) (R, error) {
	var answer func() (R, error)
	err := db.RunIndependentTx(ctx, func(ctx context.Context) error {
		earlier, err := admit[R](ctx, db, command, nil)
		if err != nil {
			return err
		}
		if earlier != nil {
			answer = earlier
			return nil
		}
		var plan CommandPlan[R]
		if err := db.RunReadSnapshot(ctx, func(ctx context.Context) (err error) {
			plan, err = prepare(ctx)
			return err
		}); err != nil {
			return pluginsdk.Refuse(err, classify)
		}
		answer = plan.reply.Decode
		return settle(ctx, db, command, plan)
	})
	if err != nil {
		var zero R
		return zero, err
	}
	return answer()
}

// Once answers a command that was already admitted as its receipt states, and
// otherwise runs it. It keeps run from repeating slow work.
func Once[R any](ctx context.Context, db framesqlite.Database, command frame.Invocation, run func(context.Context) (R, error)) (R, error) {
	stored, admitted, err := findCommand(ctx, db, command.CommandID())
	if err != nil {
		var zero R
		return zero, err
	}
	if admitted {
		return repeated[R](stored, command)
	}
	return run(ctx)
}

// InvokeAfter invokes a command whose decision needs slow work without an
// effect, which runs before the transaction opens.
func InvokeAfter[W, R any](ctx context.Context, db framesqlite.Database, command frame.Invocation, classify pluginsdk.Classifier, work func(context.Context) (W, error), prepare func(context.Context, W) (CommandPlan[R], error)) (R, error) {
	return Once(ctx, db, command, func(ctx context.Context) (R, error) {
		done, err := work(ctx)
		if err != nil {
			var zero R
			return zero, pluginsdk.Refuse(err, classify)
		}
		return Invoke(ctx, db, command, classify, func(ctx context.Context) (CommandPlan[R], error) {
			return prepare(ctx, done)
		})
	})
}

// External is a command whose effect the database cannot undo.
type External[R any] struct {
	// Accept joins the transaction that admits the command. Its error admits
	// nothing, so the command never took effect.
	Accept func(context.Context) error
	// Run performs the effect and plans what the database keeps of it. It alone
	// decides how far its caller can still interrupt it.
	Run func(context.Context) (CommandPlan[R], error)
}

// Perform admits a command, runs its effect once and retains how it ended, also
// after its caller has gone.
func Perform[R any](ctx context.Context, db framesqlite.Database, command frame.Invocation, classify pluginsdk.Classifier, external External[R]) (R, error) {
	var zero R
	if external.Run == nil {
		return zero, errors.New("managed plugin: an external command requires an effect")
	}
	earlier, err := admit[R](ctx, db, command, external.Accept)
	if err != nil {
		return zero, pluginsdk.Refuse(err, classify)
	}
	if earlier != nil {
		return earlier()
	}
	plan, end := external.Run(ctx)
	if end != nil {
		if plan, err = NewFailurePlan[R](pluginsdk.Refuse(end, classify), nil); err != nil {
			return zero, err
		}
	}
	if err := db.RunIndependentTx(context.WithoutCancel(ctx), func(ctx context.Context) error {
		return settle(ctx, db, command, plan)
	}); err != nil {
		return zero, err
	}
	return plan.reply.Decode()
}

func CommandTool[P, R any](db framesqlite.Database, config pluginsdk.ToolConfig, method string, classify pluginsdk.Classifier, prepare func(context.Context, P) (CommandPlan[R], error)) (pluginsdk.Tool, error) {
	if !db.Valid() || prepare == nil {
		return pluginsdk.Tool{}, errors.New("managed plugin: command tool requires a database and preparation")
	}
	return pluginsdk.NewCommandTool(config, pluginsdk.ToolCommand[P, R]{
		Method: method,
		Execute: func(ctx context.Context, command frame.Invocation, input P) (R, error) {
			return Invoke(ctx, db, command, classify, func(ctx context.Context) (CommandPlan[R], error) {
				return prepare(ctx, input)
			})
		},
	})
}

// CommandImplementation invokes a contributed method.
func CommandImplementation[P, R any](db framesqlite.Database, method frame.TypedMethod[P, R], classify pluginsdk.Classifier, prepare func(context.Context, P) (CommandPlan[R], error)) (frame.Implementation, error) {
	definition := method.Method()
	if !db.Valid() || prepare == nil || definition.Kind() != frame.Command {
		return frame.Implementation{}, errors.New("managed plugin: database, command method and command preparation are required")
	}
	wire, err := frame.BindTypedMethod[P, framevalue.JSON](definition)
	if err != nil {
		return frame.Implementation{}, err
	}
	return wire.ImplementInvocation(func(ctx context.Context, command frame.Invocation, input P) (framevalue.JSON, error) {
		return Invoke(ctx, db, command, classify, func(ctx context.Context) (CommandPlan[framevalue.JSON], error) {
			plan, err := prepare(ctx, input)
			if err != nil {
				return CommandPlan[framevalue.JSON]{}, err
			}
			reply, err := plan.reply.ForMethod(definition)
			return CommandPlan[framevalue.JSON]{reply: reply, apply: plan.apply}, err
		})
	})
}
