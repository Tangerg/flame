package plugin

import "errors"

// ErrUnavailable reports that no plugin can serve a request now.
var ErrUnavailable = errors.New("plugin: unavailable")

// UnavailableError is the ErrUnavailable that knows which plugin cannot serve and
// why. It hides what its cause matches: why a plugin cannot run says nothing
// about the request that needs it.
type UnavailableError struct {
	name  string
	state Availability
	cause error
}

// Require fails with an UnavailableError unless the choice is Available. The name
// is the plugin's title, the contribution's ID once nothing has it, or the role
// while nothing is chosen for it.
func (a Availability) Require(name string) error {
	if a == Available {
		return nil
	}
	return &UnavailableError{name: name, state: a}
}

// NotRunning reports that a plugin is enabled, but cannot run now.
func NotRunning(name string, cause error) error {
	return &UnavailableError{name: name, state: Available, cause: cause}
}

// Withdrawn reports that err is about a plugin that no longer serves this. One
// that only cannot run may serve it again.
func Withdrawn(err error) bool {
	unavailable, known := errors.AsType[*UnavailableError](err)
	return known && unavailable.state != Available
}

// Reason tells a person which plugin is in the way.
func (e *UnavailableError) Reason() string {
	switch e.state {
	case Unselected:
		return "no enabled plugin serves " + e.name
	case Missing:
		return e.name + " is no longer installed"
	case Disabled:
		return e.name + " is turned off"
	case Incompatible:
		return e.name + " no longer offers what this needs"
	}
	reason := e.name + " cannot run right now"
	if required, known := errors.AsType[*UnavailableError](e.cause); known {
		reason += ": " + required.Reason()
	}
	return reason
}

func (e *UnavailableError) Error() string {
	if e.cause == nil {
		return "plugin: " + e.Reason()
	}
	return "plugin: " + e.name + " cannot run right now: " + e.cause.Error()
}

func (e *UnavailableError) Is(target error) bool { return target == ErrUnavailable }
