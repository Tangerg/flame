package main

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
)

const blockExitCode = 2

type eventAdvice struct{ hookprovider.Advice }

// evaluate folds every matching rule into one advice.
func evaluate(ctx context.Context, evaluation hookprovider.Evaluation) hookprovider.Advice {
	run := runHookCommand
	if evaluation.DeclarativeOnly {
		run = refuseHookCommand
	}
	in := evaluation.Input
	advice := eventAdvice{hookprovider.Advice{
		Decision: hook.CommandDecision{Verdict: hook.CommandAllow}, Diagnostics: []hookprovider.Diagnostic{},
	}}
	var commandInput hook.Input
	var commandInputErr error
	commandInputReady := false
	for _, rule := range evaluation.Rules {
		if !matches(rule, in) {
			continue
		}
		if rule.Command == "" {
			advice.fold(hook.CommandAllow, "", strings.TrimSpace(rule.Inject), "")
			continue
		}
		if !commandInputReady {
			commandInput, commandInputErr = in.CommandProjection()
			commandInputReady = true
		}
		if commandInputErr != nil {
			advice.fail(rule, commandInputErr)
			continue
		}
		advice.take(rule, run(ctx, commandRequest{
			Command: rule.Command, CWD: in.CWD, Input: commandInput,
			Timeout: time.Duration(rule.EffectiveTimeoutMillis()) * time.Millisecond,
		}))
	}
	return advice.Advice
}

// An event whose input cannot be projected for a command may only be decided
// by declarative rules.
func refuseHookCommand(context.Context, commandRequest) commandResult {
	return commandResult{Err: errors.New("hook command cannot run for a declarative-only event")}
}

func (a *eventAdvice) take(rule hook.Hook, result commandResult) {
	if result.TimedOut {
		a.fail(rule, errors.Join(errors.New("hook timed out"), result.Err))
		return
	}

	out := result.Decision

	switch {
	case result.ExitCode == blockExitCode:
		reason := out.Reason
		if reason == "" {
			reason = strings.TrimSpace(result.Stderr)
		}
		a.fold(hook.CommandDeny, reason, strings.TrimSpace(out.InjectContext), "")
	case result.Err == nil && result.ExitCode == 0:
		// Exit 0 must carry a complete decoded decision. Treat a missing or
		// future verdict as a broken hook instead of silently granting it.
		if !out.Verdict.Valid() {
			a.fail(rule, errors.New("hook returned an invalid command verdict"))
			return
		}
		verdict := out.Verdict
		reason := out.Reason
		if verdict == hook.CommandDeny && reason == "" {
			reason = strings.TrimSpace(result.Stderr)
		}
		a.fold(verdict, reason, strings.TrimSpace(out.InjectContext), strings.TrimSpace(out.RewriteArguments))
	default:
		a.fail(rule, hookError(result.ExitCode, result.Stderr, result.Err))
	}
}

func (a *eventAdvice) fail(rule hook.Hook, err error) {
	message := err.Error()
	a.Diagnostics = append(a.Diagnostics, hookprovider.Diagnostic{
		Source: rule.Source, Message: strings.ToValidUTF8(message[:min(len(message), maxHookCommandOutputBytes)], ""),
	})
	if rule.FailurePolicy.Effective() == hook.FailureRequired {
		a.fold(hook.CommandDeny, "Required hook did not return a valid decision: "+rule.Source, "", "")
	}
}

func hookError(exit int, stderr string, runErr error) error {
	if s := strings.TrimSpace(stderr); s != "" {
		return errors.Join(runErr, errors.New(s))
	}
	if runErr != nil {
		return runErr
	}
	return errors.New("hook exited with code " + strconv.Itoa(exit))
}

func (a *eventAdvice) fold(verdict hook.CommandVerdict, reason, inject, rewrite string) {
	d := &a.Decision
	switch {
	case verdict == hook.CommandDeny && d.Verdict != hook.CommandDeny:
		// A denial is final, so a rewrite an earlier hook asked for no longer
		// applies. Folding in a different order must not decide the call
		// differently.
		d.Verdict, d.Reason, d.RewriteArguments = hook.CommandDeny, reason, ""
	case verdict == hook.CommandAsk && d.Verdict != hook.CommandDeny:
		d.Verdict = hook.CommandAsk
		if d.Reason == "" {
			d.Reason = reason
		}
	}
	if inject != "" {
		if d.InjectContext != "" {
			d.InjectContext += "\n"
		}
		d.InjectContext += inject
	}
	if rewrite != "" && d.RewriteArguments == "" && d.Verdict != hook.CommandDeny {
		d.RewriteArguments = rewrite
	}
}

func matches(h hook.Hook, in hook.Input) bool {
	if h.Event != in.Event {
		return false
	}
	if in.Event != hook.PreToolUse && in.Event != hook.PostToolUse {
		return true
	}
	if h.Matcher == "" {
		return true
	}
	name := ""
	if in.Tool != nil {
		name = in.Tool.Name
	}
	ok, err := path.Match(h.Matcher, name)
	return err == nil && ok
}
