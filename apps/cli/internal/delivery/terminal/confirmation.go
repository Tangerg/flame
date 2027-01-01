package terminal

import "time"

type confirmationKind uint8

const (
	confirmClearDraft confirmationKind = iota + 1
	confirmQuit
	confirmNewSession
	confirmTimeline
)

// window leaves time to read which key to repeat. Escape has other uses in
// quick succession.
func (k confirmationKind) window() time.Duration {
	switch k {
	case confirmQuit, confirmNewSession:
		return 2 * time.Second
	default:
		return 800 * time.Millisecond
	}
}

type pressConfirmation struct {
	kind     confirmationKind
	deadline time.Time
}

func (p *pressConfirmation) Confirm(kind confirmationKind, now time.Time) bool {
	if p.Armed(kind, now) {
		p.Reset()
		return true
	}
	p.kind = kind
	p.deadline = now.Add(kind.window())
	return false
}

func (p *pressConfirmation) Armed(kind confirmationKind, now time.Time) bool {
	return p.kind == kind && now.Before(p.deadline)
}

func (p *pressConfirmation) Reset() {
	*p = pressConfirmation{}
}
