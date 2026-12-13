package contract

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
)

// A Declaration gives the caller, implementation and capability the same
// immutable Frame method. Services and invocation state belong to each binding.
type Declaration[T interface{ Method() frame.Method }] func() (T, error)

func DeclareMethod[T interface{ Method() frame.Method }](compile func(frame.MethodConfig) (T, error), config frame.MethodConfig) Declaration[T] {
	return sync.OnceValues(func() (T, error) {
		if compile == nil {
			var zero T
			return zero, errors.New("plugin contract: method compiler is required")
		}
		return compile(config)
	})
}

func (d Declaration[T]) method() (frame.Method, error) {
	if d == nil {
		return frame.Method{}, errors.New("plugin contract: missing method declaration")
	}
	typed, err := d()
	if err != nil {
		return frame.Method{}, err
	}
	return typed.Method(), nil
}

type MethodSource interface {
	method() (frame.Method, error)
}

// DeclareCapability freezes a static set of unary and streaming declarations. A caller
// can replace its own Capability value without altering later resolutions.
func DeclareCapability(config CapabilityConfig, declarations ...MethodSource) func() (*Capability, error) {
	declarations = slices.Clone(declarations)
	compiled := sync.OnceValues(func() (*Capability, error) {
		methods := make([]frame.Method, len(declarations))
		for index, declaration := range declarations {
			if declaration == nil {
				return nil, errors.New("plugin contract: missing method declaration")
			}
			method, err := declaration.method()
			if err != nil {
				return nil, err
			}
			methods[index] = method
		}
		return NewCapability(config, methods...)
	})
	return func() (*Capability, error) {
		capability, err := compiled()
		if err != nil {
			return nil, err
		}
		return new(*capability), nil
	}
}

// Only the contract owner defines wire identity; deriving schemas from Go types
// would give a relocated implementation a different authority.
func BindMethod[P, R any](owner *Capability, name string) (frame.TypedMethod[P, R], error) {
	method, found := owner.Method(name)
	if !found {
		return frame.TypedMethod[P, R]{}, fmt.Errorf("plugin contract: contract does not publish method %q", name)
	}
	return frame.BindTypedMethod[P, R](method)
}

type MethodSet struct {
	owner *Capability
	errs  []error
}

func NewMethodSet(owner *Capability) *MethodSet { return &MethodSet{owner: owner} }

func Bind[P, R any](set *MethodSet, name string) frame.TypedMethod[P, R] {
	method, err := BindMethod[P, R](set.owner, name)
	set.errs = append(set.errs, err)
	return method
}

func (s *MethodSet) Err() error { return errors.Join(s.errs...) }
