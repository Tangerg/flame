package backend

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/operation"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framehost "github.com/Tangerg/frame/sdk/go/host"
)

// Grants admits a backend's calls to its host services. Frame carries the
// calling-owner invocation as evidence only; a grant is Runtime's own record
// that it is serving that invocation in a call to that backend.
type Grants struct {
	mu     sync.Mutex
	active map[grantKey][]*grant
}

type grantKey struct {
	backend    framehost.UnitRef
	invocation framecall.Invocation
}

type grant struct {
	ctx    context.Context
	scoped []frame.Implementation
}

func NewGrants() *Grants { return &Grants{active: map[grantKey][]*grant{}} }

// open admits host calls the backend relays under ctx's invocation until
// release. Scoped implementations answer only inside this call.
func (g *Grants) open(ctx context.Context, backend framehost.UnitRef, actor operation.Actor, scoped []frame.Implementation) (func(), error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, errors.New("backend: a call into a backend requires its invocation")
	}
	key := grantKey{backend: backend, invocation: invocation}
	value := &grant{ctx: operation.WithActor(ctx, actor), scoped: scoped}
	g.mu.Lock()
	g.active[key] = append(g.active[key], value)
	g.mu.Unlock()
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		remaining := slices.DeleteFunc(g.active[key], func(candidate *grant) bool { return candidate == value })
		if len(remaining) == 0 {
			delete(g.active, key)
			return
		}
		g.active[key] = remaining
	}), nil
}

// find returns the innermost call still serving the invocation.
func (g *Grants) find(backend framehost.UnitRef, invocation framecall.Invocation) *grant {
	g.mu.Lock()
	defer g.mu.Unlock()
	active := g.active[grantKey{backend: backend, invocation: invocation}]
	for index := len(active) - 1; index >= 0; index-- {
		if active[index].ctx.Err() == nil {
			return active[index]
		}
	}
	return nil
}

// within runs on the granted call's values and ends with either call.
func within(request, granted context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(context.WithoutCancel(granted))
	stopGranted := context.AfterFunc(granted, func() { cancel(context.Cause(granted)) })
	stopRequest := context.AfterFunc(request, func() { cancel(context.Cause(request)) })
	return ctx, func() {
		stopGranted()
		stopRequest()
		cancel(nil)
	}
}
