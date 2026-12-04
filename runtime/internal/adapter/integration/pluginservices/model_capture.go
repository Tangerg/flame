package pluginservices

import (
	"context"
	"errors"
	"iter"
	"slices"
	"sync"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

func (o *CallComposition) capture(ctx context.Context, resolved modeladapter.SelectedChat, use flamemodel.Use, release func() error, admit func(*chat.Request) error) (modeladapter.SelectedChat, func() error, error) {
	if release == nil {
		return modeladapter.SelectedChat{}, nil, errors.New("model composition: model release is required")
	}
	if err := use.Validate(); err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, release())
	}
	if lo.IsNil(resolved.Model()) || admit == nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(errors.New("model composition: model and admission owner are required"), release())
	}
	bindings, err := o.Resolve(ctx)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, release())
	}
	contexts, err := o.ResolveContext(ctx)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, release())
	}
	inputs, err := o.ResolveInput(ctx)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, release())
	}
	activations, err := o.resolveActivations(ctx, modelCompositionBindings(resolved, bindings, contexts, inputs))
	if err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, release())
	}
	var capture *modelCapture
	err = o.admission.Admit(ctx, func(ctx context.Context) error {
		if err := o.validateActivationsUnder(ctx, activations); err != nil {
			return err
		}
		bindings, err = plugins.BindActivations(bindings, activations)
		if err != nil {
			return err
		}
		contexts, err = plugins.BindActivations(contexts, activations)
		if err != nil {
			return err
		}
		inputs, err = plugins.BindActivations(inputs, activations)
		if err != nil {
			return err
		}
		streamer, _ := resolved.Model().(chat.Streamer)
		bound, stream := o.Bind(resolved.Model(), streamer, bindings)
		lifetime, cancel := context.WithCancelCause(ctx)
		capture = &modelCapture{activations: activations, owner: o, bindings: bindings, contexts: contexts, inputs: inputs, resolved: resolved, use: use, admit: admit, model: bound, stream: stream, lifetime: lifetime, cancel: cancel, release: release, done: make(chan struct{})}
		o.mu.Lock()
		o.captures[capture] = struct{}{}
		o.mu.Unlock()
		return nil
	})
	if err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, release())
	}
	var model chat.Model = capture
	if capture.stream != nil {
		model = &streamedModelCapture{capture}
	}
	result, err := resolved.WithModel(model)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, errors.Join(err, capture.close())
	}
	return result, capture.close, nil
}

func (o *CallComposition) Activations(ctx context.Context, bindings []plugins.ContributionBinding) ([]plugin.Activation, error) {
	activations, err := o.resolveActivations(ctx, bindings)
	if err != nil {
		return nil, err
	}
	if err := o.admission.Admit(ctx, func(ctx context.Context) error {
		return o.validateActivationsUnder(ctx, activations)
	}); err != nil {
		return nil, err
	}
	return activations, nil
}

func (o *CallComposition) resolveActivations(ctx context.Context, bindings []plugins.ContributionBinding) ([]plugin.Activation, error) {
	var activations []plugin.Activation
	for _, binding := range bindings {
		activation := binding.Activation
		if !activation.Valid() {
			// Starting a backend enters Frame admission. Recheck the selected
			// activation under that boundary once startup is complete.
			var err error
			activation, err = o.calls.pool.AwaitInstallationActivation(ctx, binding.ServerID)
			if err != nil {
				return nil, err
			}
		}
		original, err := plugins.OriginalActivation([]plugin.Activation{activation}, binding.InstallationID, binding.Digest, binding.ServerName)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(activations, original.Equal) {
			activations = append(activations, original)
		}
	}
	return activations, nil
}

func (o *CallComposition) validateActivationsUnder(ctx context.Context, activations []plugin.Activation) error {
	for _, activation := range activations {
		if err := o.calls.framework.ValidateBindingUnder(ctx, activation.Binding()); err != nil {
			return plugins.FrameworkError(err)
		}
	}
	return nil
}

func (o *CallComposition) Pending(bindings []plugins.ContributionBinding) bool {
	for _, status := range o.calls.pool.Statuses() {
		if status.State == mcpserver.ConnectionConnecting && slices.ContainsFunc(bindings, func(binding plugins.ContributionBinding) bool { return binding.ServerID == status.Server }) {
			return true
		}
	}
	return false
}

func (o *CallComposition) HeldDependencies() []plugin.Dependency {
	o.mu.Lock()
	defer o.mu.Unlock()
	var values []plugin.Dependency
	for capture := range o.captures {
		for _, activation := range capture.activations {
			values = append(values, activation.Dependencies()...)
		}
	}
	return plugin.CompactDependencies(values)
}

type modelCapture struct {
	use         flamemodel.Use
	activations []plugin.Activation
	owner       *CallComposition
	bindings    []plugins.ContributionBinding
	contexts    []plugins.ContributionBinding
	inputs      []plugins.ContributionBinding
	resolved    modeladapter.SelectedChat
	admit       func(*chat.Request) error
	model       chat.Model
	stream      chat.Streamer
	lifetime    context.Context
	cancel      context.CancelCauseFunc
	release     func() error
	mu          sync.Mutex
	closed      bool
	active      sync.WaitGroup
	done        chan struct{}
	err         error
}

func (c *modelCapture) enter(ctx context.Context) (context.Context, func(), string, error) {
	invocation, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil || invocation.Target.Scope != extension.ScopeCall {
		return nil, nil, "", errors.Join(err, errors.New("model composition: model call identity is required"))
	}
	c.mu.Lock()
	if c.closed || c.lifetime.Err() != nil {
		c.mu.Unlock()
		return nil, nil, "", errors.Join(pluginmcp.ErrStaleCall, frame.ContextError(c.lifetime))
	}
	c.active.Add(1)
	c.mu.Unlock()
	calling, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(c.lifetime, func() { cancel(context.Cause(c.lifetime)) })
	return calling, func() { stop(); cancel(nil); c.active.Done() }, invocation.ID, nil
}

func (c *modelCapture) prepare(ctx context.Context, request *chat.Request) (*chat.Request, error) {
	activations, err := c.owner.Activations(ctx, modelCompositionBindings(c.resolved, c.bindings, c.contexts, c.inputs))
	if err != nil {
		return nil, err
	}
	if !slices.EqualFunc(activations, c.activations, plugin.Activation.Equal) {
		return nil, plugin.ErrStale
	}
	prepared, err := c.resolved.PrepareRequest(request)
	if err != nil {
		return nil, err
	}
	request = prepared
	if err := c.admit(request); err != nil {
		return nil, err
	}
	material, err := c.owner.PrepareContext(ctx, c.contexts, c.resolved.Selection(), c.use, request, callerUserMessage(request.Messages), nil)
	if err != nil {
		return nil, err
	}
	sent := request.Clone()
	sent.Messages = append(sent.Messages, material...)
	sent, err = c.owner.PrepareInput(ctx, c.inputs, c.resolved.Selection(), sent)
	if err != nil {
		return nil, err
	}
	if err := c.admit(sent); err != nil {
		return nil, err
	}
	if err := c.resolved.AdmitRequest(ctx, sent); err != nil {
		return nil, err
	}
	return sent, nil
}

func (c *modelCapture) Call(ctx context.Context, request *chat.Request) (response *chat.Response, returned error) {
	calling, leave, callID, err := c.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	calling, finish, err := executionctx.StartIndependentModelCall(calling, callID, c.resolved.Selection())
	if err != nil {
		return nil, err
	}
	outcome := errors.New("model call: captured call did not return normally")
	defer func() { returned = errors.Join(returned, finish(calling, outcome)) }()
	sent, err := c.prepare(calling, request)
	if err != nil {
		outcome = err
		return nil, err
	}
	response, outcome = c.model.Call(calling, sent)
	return response, outcome
}

type streamedModelCapture struct{ *modelCapture }

func (c *streamedModelCapture) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	request = request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		sender := newModelStreamSender(yield)
		defer sender.finish()
		calling, leave, callID, err := c.enter(ctx)
		if err != nil {
			sender.fail(err)
			return
		}
		defer leave()
		calling, finish, err := executionctx.StartIndependentModelCall(calling, callID, c.resolved.Selection())
		if err != nil {
			sender.fail(err)
			return
		}
		outcome := errors.New("model call: captured stream did not return normally")
		defer func() {
			if err := finish(calling, errors.Join(outcome, context.Cause(calling))); err != nil {
				sender.fail(err)
			}
		}()
		sent, err := c.prepare(calling, request)
		if err != nil {
			outcome = err
			sender.fail(err)
			return
		}
		var observed error
		c.stream.Stream(calling, sent)(func(delta *chat.ResponseDelta, err error) bool {
			observed = errors.Join(observed, err)
			return sender.send(delta, err)
		})
		outcome = observed
	}
}

func (c *modelCapture) close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		<-c.done
		return c.err
	}
	c.closed = true
	c.mu.Unlock()
	c.cancel(pluginmcp.ErrStaleCall)
	c.active.Wait()
	c.err = c.release()
	o := c.owner
	o.mu.Lock()
	delete(o.captures, c)
	o.mu.Unlock()
	close(c.done)
	return c.err
}

func modelCompositionBindings(resolved modeladapter.SelectedChat, observers, contexts, inputs []plugins.ContributionBinding) []plugins.ContributionBinding {
	bindings := slices.Concat(observers, contexts, inputs)
	if capture, found := resolved.Capture(); found {
		bindings = append(bindings, capture.Binding)
	}
	return bindings
}
