package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func newUnit(db sqlite.Database) (backend.Unit, error) {
	if !db.Valid() {
		return backend.Unit{}, errors.New("hooks: private command store is required")
	}
	contract, err := hookprovider.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	read, err := hookprovider.DiscoverMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	execute, err := hookprovider.EvaluateMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	discovery, err := read.ImplementQuery(discover)
	if err != nil {
		return backend.Unit{}, err
	}
	evaluation, err := execute.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, evaluation hookprovider.Evaluation) (hookprovider.Advice, error) {
		return evaluateEvent(ctx, db, invocation, evaluation)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "hooks",
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {discovery, evaluation}},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

const contribution = "hook-provider"

func evaluateEvent(ctx context.Context, db sqlite.Database, invocation frame.Invocation, evaluation hookprovider.Evaluation) (hookprovider.Advice, error) {
	receipt, reply, err := pluginstorage.AdmitCommand(ctx, db, invocation.Member(), invocation.CommandID(), invocation.Input(), func(context.Context) error {
		if err := evaluation.Validate(); err != nil {
			return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: err.Error()}
		}
		return nil
	})
	if err != nil {
		return hookprovider.Advice{}, err
	}
	if len(reply) != 0 {
		return pluginsdk.DecodeReply[hookprovider.Advice](reply)
	}
	advice := hookprovider.Advice{Diagnostics: []hookprovider.Diagnostic{}}
	executor := &eventCommands{db: db, eventID: invocation.CommandID(), reconcileOnly: !receipt.NewlyAdmitted()}
	var commands commandRunner = executor
	if evaluation.DeclarativeOnly {
		commands = declarativeOnly{}
	}
	evaluator, err := newPolicyEvaluator(commands, func(_ context.Context, source string, err error) {
		advice.Diagnostics = append(advice.Diagnostics, hookprovider.Diagnostic{Source: source, Message: err.Error()})
	})
	if err != nil {
		return hookprovider.Advice{}, err
	}
	decision := evaluator.Run(ctx, evaluation.Rules, evaluation.Input)
	if executor.uncertain != nil {
		return hookprovider.Advice{}, executor.uncertain
	}
	advice.Decision = decision.CommandDecision
	if err := advice.Validate(); err != nil {
		return hookprovider.Advice{}, err
	}
	encoded, err := pluginsdk.EncodeReply(advice, nil, nil)
	if err != nil {
		return hookprovider.Advice{}, err
	}
	if err := receipt.Complete(context.WithoutCancel(ctx), encoded.Bytes()); err != nil {
		return hookprovider.Advice{}, err
	}
	return advice, nil
}

type eventCommands struct {
	reconcileOnly bool
	db            sqlite.Database
	eventID       string
	uncertain     error
}

func (e *eventCommands) RunHookCommand(ctx context.Context, req commandRequest) commandResult {
	if e.uncertain != nil {
		return commandResult{Err: e.uncertain, ExitCode: -1}
	}
	request := hookprovider.Command{Command: req.Command, CWD: req.CWD, Input: req.Input, TimeoutMillis: req.Timeout.Milliseconds()}
	input, err := framevalue.EncodeJSON(request)
	if err != nil {
		e.uncertain = err
		return commandResult{Err: err, ExitCode: -1}
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d", e.eventID, req.Ordinal))))
	result, err := e.rule(ctx, id, input)
	if err != nil {
		e.uncertain = err
		return commandResult{ExitCode: -1, Err: err}
	}
	out := commandResult{ExitCode: result.ExitCode, Stderr: result.Stderr}
	if result.Decision != nil {
		out.Decision = *result.Decision
	}
	if failure := result.Failure; failure != nil {
		out.Err = errors.New(failure.Message)
		out.TimedOut = failure.Kind == hookprovider.TimedOut
	}
	return out
}

const ruleCommandReceipt = "hooks.rule-command"

func (e *eventCommands) rule(ctx context.Context, id string, input framevalue.JSON) (hookprovider.Result, error) {
	if e.reconcileOnly {
		_, original, reply, err := pluginstorage.ResumeCommand(ctx, e.db, ruleCommandReceipt, id)
		if errors.Is(err, sql.ErrNoRows) {
			return hookprovider.Result{}, pluginstorage.ErrCommandUnconfirmed
		}
		if err != nil {
			return hookprovider.Result{}, err
		}
		if original != input {
			return hookprovider.Result{}, frame.ErrConflict
		}
		if len(reply) == 0 {
			return hookprovider.Result{}, pluginstorage.ErrCommandUnconfirmed
		}
		return pluginsdk.DecodeReply[hookprovider.Result](reply)
	}
	var request hookprovider.Command
	prepared, reply, err := pluginstorage.AdmitCommand(ctx, e.db, ruleCommandReceipt, id, input, func(context.Context) error {
		if err := json.Unmarshal(input.Bytes(), &request, json.RejectUnknownMembers(true)); err != nil {
			return err
		}
		if err := request.Validate(); err != nil {
			return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: err.Error()}
		}
		return nil
	})
	if err != nil {
		return hookprovider.Result{}, err
	}
	if len(reply) != 0 {
		return pluginsdk.DecodeReply[hookprovider.Result](reply)
	}
	if !prepared.NewlyAdmitted() {
		return hookprovider.Result{}, pluginstorage.ErrCommandUnconfirmed
	}
	result := (Shell{}).RunHookCommand(ctx, commandRequest{Command: request.Command, CWD: request.CWD, Input: request.Input, Timeout: time.Duration(request.TimeoutMillis) * time.Millisecond}).project()
	if err := result.Validate(); err != nil {
		return hookprovider.Result{}, err
	}
	encoded, err := pluginsdk.EncodeReply(result, nil, nil)
	if err != nil {
		return hookprovider.Result{}, err
	}
	if err := prepared.Complete(context.WithoutCancel(ctx), encoded.Bytes()); err != nil {
		return hookprovider.Result{}, err
	}
	return result, nil
}
