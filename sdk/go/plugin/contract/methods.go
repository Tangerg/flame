package contract

import (
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"
)

// Only the contract owner defines wire identity; deriving schemas from Go types
// would give a relocated implementation a different authority.
func BindMethod[P, R any](owner *Capability, name string) (frame.TypedMethod[P, R], error) {
	method, err := ownedMethod(owner, name)
	if err != nil {
		return frame.TypedMethod[P, R]{}, err
	}
	return frame.BindTypedMethod[P, R](method)
}

func ownedMethod(owner *Capability, name string) (*frame.Method, error) {
	if owner == nil {
		return nil, errors.New("plugin contract: method owner is required")
	}
	method, found := owner.Method(name)
	if !found {
		return nil, fmt.Errorf("plugin contract: contract does not publish method %q", name)
	}
	return method, nil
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
