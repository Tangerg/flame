package execution

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/agent/interaction"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type observedInteractionTool struct {
	ref               tool.Ref
	receiptRelease    *framevalue.Digest
	sourceFingerprint framevalue.Digest
	inner             toolcontract.Tool
	contract          toolcontract.Contract
	session           *interactionSession
	authorizer        interactionToolAuthorizer
	hooks             interactionToolHooks
	offloadPolicy     toolResultOffloadPolicy
	start             runs.RootExecutionStart
	// scriptCatalog holds every Tool of the Run when this Tool is run_script.
	scriptCatalog map[tool.Ref]*observedInteractionTool
}

func (o *observedInteractionTool) Definition() toolcontract.Definition {
	return o.contract.Definition()
}

func (o *observedInteractionTool) Unwrap() toolcontract.Tool { return o.inner }

// Scope reads capabilities through Unwrap. An admitted call may pause for
// approval or have its arguments rewritten, even if the inner tool is read-only.
func (*observedInteractionTool) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	return nil
}

// Call decides how a model Tool call ended. Only a Tool that ran can leave its
// outcome unknown, and only by saying so. Whatever kept a call from starting
// refuses it.
func (o *observedInteractionTool) Call(ctx context.Context, bound toolcontract.Invocation) (toolcontract.Result, error) {
	call, err := o.dispatched(ctx, bound)
	if err != nil {
		return toolcontract.Result{}, neverRan(ctx, err)
	}
	ctx = o.callContext(ctx, call)
	prepared, err := o.prepare(ctx, bound, call)
	if err != nil {
		prepared = preparedCall{arguments: call.proposed, failure: neverRan(ctx, err)}
	}
	if prepared.input != nil {
		return toolcontract.Result{InputRequest: prepared.input}, nil
	}
	binding, err := o.commitStart(ctx, call, prepared)
	if err != nil && prepared.failure == nil {
		prepared.failure = neverRan(ctx, err)
	}
	if prepared.failure != nil {
		return toolcontract.Result{}, prepared.failure
	}
	ctx, mutatedPaths := toolset.TrackFileMutations(ctx)
	ran, err := o.perform(ctx, call, binding, prepared)
	if err == nil && ran.InputRequest != nil {
		o.session.suspendToolCall(call.id.String())
		return ran, nil
	}
	failure, ended := toolcontract.ClassifyFailure(err)
	if err != nil && !ended {
		o.session.effectFailures.record(call.invocation.Effect.ID(), err)
		return toolcontract.Result{}, err
	}
	projection := o.projectToolResult(ran.Output, failure, mutatedPaths())
	o.session.presentToolCall(call.id.String(), projection.presentation)
	if projection.failure.Kind() != toolcontract.FailureKindRejected {
		o.runAfterToolUseHook(ctx, call.id, prepared.arguments, projection.output, projection.failure.Kind())
	}
	if projection.failure != nil {
		return toolcontract.Result{}, projection.failure
	}
	return toolcontract.Result{Output: projection.output}, nil
}

func refused(reason string) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, errors.New(strings.ToValidUTF8(reason, "\uFFFD")))
}

// neverRan refuses a call that a fault or a stop kept from starting. What the
// cause asserts about its own operation says nothing about the Tool.
func neverRan(ctx context.Context, cause error) error {
	if ctx.Err() != nil {
		return refused("the call was stopped before it ran")
	}
	return refused("the call did not run: " + run.Diagnostic(cause))
}

// toolDispatch is one call as Scope dispatched it.
type toolDispatch struct {
	invocation interaction.ToolInvocation
	id         runs.InvocationID
	member     runs.ExecutorMember
	proposed   tool.Arguments
}

func (o *observedInteractionTool) dispatched(ctx context.Context, bound toolcontract.Invocation) (toolDispatch, error) {
	if err := o.session.awaitDispatchSegment(ctx); err != nil {
		return toolDispatch{}, err
	}
	invocation, dispatched := interaction.ToolInvocationFromContext(ctx)
	if !dispatched || invocation.IdempotencyKey() != bound.IdempotencyKey() || invocation.ToolCall().Name != o.contract.Name() {
		return toolDispatch{}, errors.New("execution: Tool invocation differs from its dispatch")
	}
	id, err := toolInvocationID(invocation)
	if err != nil {
		return toolDispatch{}, err
	}
	member, hasCaller := o.session.toolCallMember(invocation.Effect.ID().Process)
	if !hasCaller {
		return toolDispatch{}, errors.New("execution: Tool call has no calling Interaction member")
	}
	proposed, err := tool.ParseArguments(bound.Arguments())
	if err != nil {
		return toolDispatch{}, err
	}
	return toolDispatch{invocation: invocation, id: id, member: member, proposed: proposed}, nil
}

func (o *observedInteractionTool) callContext(ctx context.Context, call toolDispatch) context.Context {
	id := call.id.String()
	ctx = runExecutionContext(ctx, o.session.scope, o.start)
	ctx = o.session.modelCallContext(ctx, call.member, id)
	ctx = operation.Adopt(ctx, id, extension.Model, call.member.MemberID)
	return runinput.WithCapabilities(ctx, o.start.InterruptTypes)
}

// commitStart captures how the call enters the product before publishing it, so
// its result finds the same start however the call ends.
func (o *observedInteractionTool) commitStart(ctx context.Context, call toolDispatch, prepared preparedCall) (runs.ToolBinding, error) {
	effect, proposal := call.invocation.Effect.ID(), call.invocation.ToolCall()
	capture := toolCallCapture{
		MemberID: call.member.MemberID, ProcessID: effect.Process,
		Start: runs.ToolCallStarted{
			CallID: call.id.String(), ModelCallSequence: call.invocation.ModelCallSequence(), ToolCallIndex: call.invocation.ToolCallIndex(),
			SourceCallID: proposal.ID, ToolName: proposal.Name, Title: o.Definition().Title,
			Source: o.ref, SourceFingerprint: o.sourceFingerprint,
			Input: transcript.AdmittedInput(prepared.arguments), SafetyClass: o.ref.SafetyClass(),
		},
	}
	recoverable := o.receiptRelease != nil && prepared.failure == nil
	if recoverable {
		capture.Receipt = &toolReceiptEvidence{EffectID: effect, Release: *o.receiptRelease, Authority: o.sourceFingerprint}
	}
	if err := o.session.captureToolCall(capture); err != nil {
		return runs.ToolBinding{}, err
	}
	var started runs.ExecutionFact = capture.Start
	if recoverable {
		var err error
		started, err = o.recoverableStart(ctx, capture.Start)
		if err != nil {
			return runs.ToolBinding{}, err
		}
	}
	return o.session.publishFact(ctx, call.member, started)
}

// recoverableStart adds what a later Runtime needs to ask the original source
// how the call ended.
func (o *observedInteractionTool) recoverableStart(ctx context.Context, start runs.ToolCallStarted) (runs.ToolCallPrepared, error) {
	inspection, err := o.session.inspectCommittedTree(ctx)
	if err != nil {
		return runs.ToolCallPrepared{}, err
	}
	checkpoint, err := o.session.executorCheckpoint(inspection)
	if err != nil {
		return runs.ToolCallPrepared{}, err
	}
	server, _, _ := start.Source.MCP()
	installation, _ := server.Origin().Installation()
	calling, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return runs.ToolCallPrepared{}, err
	}
	caller, err := toolset.CaptureToolCaller(o.inner, calling)
	if err != nil {
		return runs.ToolCallPrepared{}, err
	}
	return runs.ToolCallPrepared{Start: start, Context: checkpoint, Caller: caller}, nil
}

func (o *observedInteractionTool) perform(ctx context.Context, call toolDispatch, binding runs.ToolBinding, prepared preparedCall) (toolcontract.Result, error) {
	if name, ok := o.ref.BuiltIn(); ok && name.ResultShape() == extension.ResultShapeCommand {
		ctx = executionctx.WithToolOutput(ctx, binding, func(text string) bool {
			return o.session.lifetime.offer(runs.ExecutorEvent{
				Member: call.member, Payload: runs.ToolOutputDelta{CallID: call.id.String(), Text: text},
			})
		})
	}
	if o.scriptCatalog != nil {
		tools, err := o.scriptTools(call.id, call.member, prepared.arguments, prepared.approved)
		if err != nil {
			return toolcontract.Result{}, neverRan(ctx, err)
		}
		ctx = toolset.WithScriptTools(ctx, tools)
	}
	return o.run(ctx, prepared.invocation)
}

func (o *observedInteractionTool) run(ctx context.Context, admitted toolcontract.Invocation) (toolcontract.Result, error) {
	result, err := o.inner.Call(ctx, admitted)
	if stopped := ctx.Err(); stopped != nil && errors.Is(err, stopped) && o.contract.Effect() == toolcontract.EffectSafe {
		// A Tool that changes nothing left nothing else to report.
		err = errors.New("the call was stopped before it returned a result")
	}
	return o.outcome(result, err)
}

// outcome reads how a call ended from what its Tool returned, now or in the
// receipt it kept.
func (o *observedInteractionTool) outcome(result toolcontract.Result, err error) (toolcontract.Result, error) {
	if err == nil {
		err = o.contract.ValidateResult(result)
	}
	if err != nil {
		return toolcontract.Result{}, pluginsdk.ToolFailure(o.contract.Effect(), err)
	}
	return result, nil
}

type projectedToolResult struct {
	output       toolcontract.Output
	presentation runs.ToolPresentation
	failure      *toolcontract.Failure
}

// projectToolResult renders the end of a call for the model and the product. The
// call has ended even if they cannot hold its result, which then fails it.
func (o *observedInteractionTool) projectToolResult(output toolcontract.Output, failure *toolcontract.Failure, mutatedPaths []string) projectedToolResult {
	if failure != nil {
		output = failure.Output()
	}
	projection, err := o.presentOutput(output, failure)
	if err != nil {
		unrecorded := pluginsdk.ToolFailure(toolcontract.EffectSafe, fmt.Errorf("the tool ended, but its result cannot be recorded: %w", err))
		failure, _ = toolcontract.ClassifyFailure(unrecorded)
		projection = projectedToolResult{output: failure.Output(), failure: failure}
	}
	projection.presentation.MutatedPaths = mutatedPaths
	return projection
}

func (o *observedInteractionTool) presentOutput(output toolcontract.Output, failure *toolcontract.Failure) (projectedToolResult, error) {
	output = modeladapter.WithoutToolResultReferences(output)
	projection := projectedToolResult{output: output, failure: failure}
	if failure.Kind() != toolcontract.FailureKindRejected {
		var err error
		name, _ := o.ref.BuiltIn()
		projection.output, projection.presentation.Offload, err = o.offloadPolicy.project(name, output)
		if err != nil {
			return projectedToolResult{}, err
		}
	}
	structured := projection.output
	if offload := projection.presentation.Offload; offload != nil && offload.Ref.ModelOnly {
		structured = output
	}
	parsed, present, err := runtimeToolResult(structured)
	if err != nil {
		return projectedToolResult{}, err
	}
	if present {
		projection.presentation.Result = new(toolset.Present(o.ref, parsed))
	}
	if failure != nil {
		// Scope settles a failure from Failure.Output, so the projection goes there.
		projection.failure, err = toolcontract.NewFailure(toolcontract.FailureConfig{
			Kind: failure.Kind(), Output: projection.output, Cause: failure,
		})
	}
	return projection, err
}

func (o *observedInteractionTool) runAfterToolUseHook(
	ctx context.Context,
	callID runs.InvocationID,
	arguments tool.Arguments,
	output toolcontract.Output,
	failureKind toolcontract.FailureKind,
) {
	hookCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auxiliaryOperationTimeout)
	defer cancel()
	name := o.contract.Name()
	result, err := hookToolOutput(output)
	if err == nil {
		err = o.hooks.AfterToolUse(hookCtx, InteractionToolHookInput{
			SessionID: o.start.SessionID, CWD: o.start.CWD, WorkspaceCWD: o.start.WorkspaceCWD,
			ToolName: name, Arguments: arguments, Result: result, FailureKind: failureKind,
		})
	}
	if err != nil {
		slog.ErrorContext(hookCtx, "execution: post-tool hook failed",
			telemetry.SessionID(o.start.SessionID), telemetry.ToolName(name), telemetry.ToolCallID(callID.String()), telemetry.Error(err),
		)
	}
}

func runtimeToolResult(output toolcontract.Output) (tool.Result, bool, error) {
	if len(output.Content) == 0 && len(output.Details) == 0 {
		return tool.Result{}, false, nil
	}
	if len(output.Details) > 0 {
		parsed, err := tool.ParseResult(output.Details)
		return parsed, true, err
	}
	if text, textual := output.Text(); textual {
		if parsed, err := tool.ParseResult([]byte(text)); err == nil {
			return parsed, true, nil
		}
		result, err := tool.NewResult(text)
		return result, true, err
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		return tool.Result{}, false, err
	}
	parsed, err := tool.ParseResult(encoded)
	return parsed, true, err
}

func hookToolOutput(output toolcontract.Output) (string, error) {
	if text, textual := output.Text(); textual {
		return text, nil
	}
	encoded, err := json.Marshal(output)
	return string(encoded), err
}

func wrapInteractionTools(
	ctx context.Context,
	manifest toolset.Manifest,
	session *interactionSession,
	config InteractionExecutorConfig,
	offloadPolicy toolResultOffloadPolicy,
	start runs.RootExecutionStart,
) (visible []toolcontract.Tool, deferred []toolcontract.Tool, owners map[tool.Ref]*observedInteractionTool, err error) {
	wrapping := toolWrapping{
		session: session, config: config, offloadPolicy: offloadPolicy, start: start,
		owners: make(map[tool.Ref]*observedInteractionTool),
	}
	visible, err = wrapping.wrapAll(ctx, manifest.Visible)
	if err != nil {
		return nil, nil, nil, err
	}
	deferred, err = wrapping.wrapAll(ctx, manifest.Deferred)
	return visible, deferred, wrapping.owners, err
}

type toolWrapping struct {
	session       *interactionSession
	config        InteractionExecutorConfig
	offloadPolicy toolResultOffloadPolicy
	start         runs.RootExecutionStart
	owners        map[tool.Ref]*observedInteractionTool
}

func (w toolWrapping) wrapAll(ctx context.Context, values []toolcontract.Tool) ([]toolcontract.Tool, error) {
	wrapped := make([]toolcontract.Tool, len(values))
	for index, executable := range values {
		observed, err := w.observe(ctx, executable)
		if err != nil {
			return nil, fmt.Errorf("execution: Interaction Tool[%d]: %w", index, err)
		}
		w.owners[observed.ref] = observed
		wrapped[index] = observed
	}
	return wrapped, nil
}

func (w toolWrapping) observe(ctx context.Context, executable toolcontract.Tool) (*observedInteractionTool, error) {
	binding, err := toolcontract.Bind(executable)
	if err != nil {
		return nil, err
	}
	ref, err := toolset.Identify(executable)
	if err != nil {
		return nil, err
	}
	fingerprint, err := toolset.SourceFingerprint(executable, ref)
	if err != nil {
		return nil, err
	}
	observed := &observedInteractionTool{
		ref: ref, sourceFingerprint: fingerprint, inner: executable, contract: binding.Contract(), session: w.session,
		authorizer: w.config.ToolAuthorizer,
		hooks:      w.config.ToolHooks, offloadPolicy: w.offloadPolicy,
		start: w.start,
	}
	if err := observed.captureReceiptSource(ctx, w.config.OriginalToolResults); err != nil {
		return nil, err
	}
	if ref.IsBuiltIn(builtincontract.RunScript) {
		observed.scriptCatalog = w.owners
	}
	return observed, nil
}

func (o *observedInteractionTool) captureReceiptSource(ctx context.Context, results originalToolResults) error {
	server, _, mcp := o.ref.MCP()
	if !mcp || results == nil {
		return nil
	}
	if _, installed := server.Origin().Installation(); !installed {
		return nil
	}
	dependency, found := toolset.InstallationDependency(o.inner)
	if !found {
		return fmt.Errorf("tool: installed tool %s has no captured release", o.ref)
	}
	activation, err := toolset.InstallationActivation(o.inner)
	if err != nil {
		return err
	}
	owned, err := results.OwnsToolSource(ctx, o.ref, dependency.Digest, activation)
	if err != nil {
		return err
	}
	if owned {
		o.receiptRelease = new(dependency.Digest)
	}
	return nil
}
