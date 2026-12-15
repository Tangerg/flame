// Package errkind classifies a single failure without introducing another cause.
package errkind

// Kind is a sentinel for errors.Is. Each call to New gives a distinct identity.
type Kind struct{ message string }

func New(message string) *Kind { return &Kind{message: message} }

func (k *Kind) Error() string { return k.message }

// Wrap keeps the original cause visible to errors.Is and errors.As.
// Independent errors remain separate when the cause reports more than one.
func (k *Kind) Wrap(cause error) error {
	if cause == nil {
		return nil
	}
	return &classified{kind: k, cause: cause}
}

type classified struct {
	kind  *Kind
	cause error
}

func (e *classified) Error() string        { return e.kind.message + ": " + e.cause.Error() }
func (e *classified) Is(target error) bool { return target == e.kind }
func (e *classified) Unwrap() error        { return e.cause }
