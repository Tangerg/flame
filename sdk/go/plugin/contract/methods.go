package contract

import (
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"
)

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
