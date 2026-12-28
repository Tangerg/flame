package lsp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/frame/sdk/go"
)

var ErrNoServer = errors.New("lsp: no language server for target")

var errClosed = errors.New("lsp: servers closed")

const diagnosticsSettle = 3 * time.Second

type Servers struct {
	lifetime context.Context
	cancel   context.CancelFunc
	table    *serverTable

	mu    sync.Mutex
	slots map[serverClientKey]*clientSlot

	closeOnce sync.Once
	closeErr  error
}

type clientSlot struct {
	done   chan struct{}
	client *client
	err    error
}

func NewServers(lifetime context.Context, specs []ServerSpec) (*Servers, error) {
	table, err := newServerTable(specs)
	if err != nil {
		return nil, err
	}
	lifetime, cancel := context.WithCancel(lifetime)
	return &Servers{
		lifetime: lifetime,
		cancel:   cancel,
		table:    table,
		slots:    map[serverClientKey]*clientSlot{},
	}, nil
}

type serverClientKey struct {
	root string
	name string
}

func compareServerClientKeys(left, right serverClientKey) int {
	if compared := cmp.Compare(left.root, right.root); compared != 0 {
		return compared
	}
	return cmp.Compare(left.name, right.name)
}

func (s *Servers) clientForFile(ctx context.Context, root, abs string) (*client, error) {
	spec, ok := s.table.forFile(abs)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoServer, filepath.Ext(abs))
	}
	return s.clientFor(ctx, root, spec)
}

// A name locates a slot. The open directory decides whether the connection still
// belongs to that workspace. Do not hold the server table lock across a filesystem call.
func (s *Servers) clientFor(ctx context.Context, root string, spec ServerSpec) (*client, error) {
	key := serverClientKey{root: root, name: spec.Name}
	var stale *clientSlot
	for {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		s.mu.Lock()
		if s.slots == nil {
			s.mu.Unlock()
			return nil, errClosed
		}
		slot := s.slots[key]
		if slot == nil || slot == stale {
			pending := &clientSlot{done: make(chan struct{})}
			s.slots[key] = pending
			s.mu.Unlock()

			// All waiters share the startup, which belongs to the component.
			go s.launchClient(key, spec, pending, slot)
			return pending.wait(ctx)
		}
		s.mu.Unlock()
		current, err := slot.wait(ctx)
		if err != nil {
			return nil, err
		}
		ok, err := current.reusable()
		if err != nil {
			return nil, err
		}
		if ok {
			return current, nil
		}
		stale = slot
	}
}

func (s *Servers) launchClient(key serverClientKey, spec ServerSpec, pending, previous *clientSlot) {
	c, err := replaceClient(s.lifetime, key.root, spec, previous)
	s.mu.Lock()
	defer s.mu.Unlock()
	pending.client, pending.err = c, err
	if s.slots == nil {
		pending.err = errClosed
	} else if err != nil && c == nil {
		delete(s.slots, key)
	}
	close(pending.done)
}

// A failed launch with a client still attached fences its slot until shutdown.
func replaceClient(ctx context.Context, root string, spec ServerSpec, previous *clientSlot) (*client, error) {
	if previous != nil {
		if err := previous.client.close().retirementError(); err != nil {
			return previous.client, fmt.Errorf("lsp: retire %s before replacement: %w", spec.Name, err)
		}
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	c, err := startClient(ctx, spec, root)
	if err != nil && c != nil {
		end := c.close()
		err = errors.Join(err, end.err())
		if end.retirementError() == nil {
			c = nil
		}
	}
	return c, err
}

func (slot *clientSlot) wait(ctx context.Context) (*client, error) {
	select {
	case <-slot.done:
		if slot.err != nil {
			return nil, slot.err
		}
		return slot.client, nil
	case <-ctx.Done():
		return nil, frame.ContextError(ctx)
	}
}

func resolve(root, file string) string {
	if filepath.IsAbs(file) {
		return filepath.Clean(file)
	}
	return filepath.Join(root, file)
}

func (s *Servers) Definition(ctx context.Context, root, file string, pos Position) ([]Location, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.definition(ctx, abs, pos)
}

func (s *Servers) References(ctx context.Context, root, file string, pos Position) ([]Location, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.references(ctx, abs, pos)
}

func (s *Servers) Implementation(ctx context.Context, root, file string, pos Position) ([]Location, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.implementation(ctx, abs, pos)
}

func (s *Servers) IncomingCalls(ctx context.Context, root, file string, pos Position) ([]Symbol, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.callHierarchy(ctx, abs, pos, (*client).incomingCalls)
}

func (s *Servers) OutgoingCalls(ctx context.Context, root, file string, pos Position) ([]Symbol, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.callHierarchy(ctx, abs, pos, (*client).outgoingCalls)
}

func (s *Servers) Hover(ctx context.Context, root, file string, pos Position) (string, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return "", err
	}
	return c.hover(ctx, abs, pos)
}

func (s *Servers) DocumentSymbols(ctx context.Context, root, file string) ([]Symbol, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.documentSymbols(ctx, abs)
}

func (s *Servers) WorkspaceSymbols(ctx context.Context, root, query string) ([]Symbol, error) {
	specs := s.table.forRoot(root)
	if len(specs) == 0 {
		return nil, ErrNoServer
	}
	var out []Symbol
	var errs []error
	for _, spec := range specs {
		if err := frame.ContextError(ctx); err != nil {
			return nil, errors.Join(append(errs, err)...)
		}
		c, err := s.clientFor(ctx, root, spec)
		if err != nil {
			errs = append(errs, fmt.Errorf("lsp: start %s for workspace symbols: %w", spec.Name, err))
			continue
		}
		syms, err := c.workspaceSymbols(ctx, query)
		if err != nil {
			errs = append(errs, fmt.Errorf("lsp: query workspace symbols from %s: %w", spec.Name, err))
			continue
		}
		out = append(out, syms...)
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, errors.Join(append(errs, err)...)
	}
	return out, errors.Join(errs...)
}

func (s *Servers) Diagnostics(ctx context.Context, root, file string) ([]Diagnostic, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.diagnostics(ctx, abs, diagnosticsSettle)
}

func (s *Servers) InspectDocument(ctx context.Context, root, file string, content []byte) ([]Diagnostic, error) {
	abs := resolve(root, file)
	c, err := s.clientForFile(ctx, root, abs)
	if err != nil {
		return nil, err
	}
	return c.diagnosticsContent(ctx, abs, content, diagnosticsSettle)
}

func (s *Servers) Supported(file string) bool {
	_, ok := s.table.forFile(file)
	return ok
}

func (s *Servers) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		slots := s.slots
		s.slots = nil
		s.mu.Unlock()

		s.cancel()
		var errs []error
		for _, key := range slices.SortedFunc(maps.Keys(slots), compareServerClientKeys) {
			slot := slots[key]
			<-slot.done
			if slot.client != nil {
				if err := slot.client.close().err(); err != nil {
					errs = append(errs, err)
				}
			}
		}
		s.closeErr = errors.Join(errs...)
	})
	return s.closeErr
}
