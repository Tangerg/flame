// Package mutation owns what the CLI knows about a change it asks for: the
// identity under which the Runtime decides it once, and how the end of an
// attempt without an answer is found out.
package mutation

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type CommandID string

func NewCommandID() CommandID {
	var entropy [16]byte
	rand.Read(entropy[:])
	return CommandID("cli_" + hex.EncodeToString(entropy[:]))
}

func (c CommandID) Validate() error { return protocol.ValidateIdempotencyKey(string(c)) }

// Command is the identity of one change. The Runtime keeps its decision at
// least until the deadline, so the same request may be sent again until then.
type Command struct {
	ID    CommandID `json:"id"`
	Until time.Time `json:"until"`
}

func (c Command) Is(id CommandID) bool { return c.ID == id }

func (c Command) Validate() error {
	if c.Until.IsZero() {
		return errors.New("command has no deadline")
	}
	return c.ID.Validate()
}

// ReplayPolicy tells how long the connected Runtime keeps a decision.
type ReplayPolicy struct {
	scope     string
	retention time.Duration
	now       func() time.Time
}

func NewReplayPolicy(server protocol.ServerCapabilities, now func() time.Time) (ReplayPolicy, error) {
	if now == nil {
		return ReplayPolicy{}, errors.New("command replay policy clock is nil")
	}
	if server.Scope == "" || strings.TrimSpace(server.Scope) != server.Scope {
		return ReplayPolicy{}, errors.New("invalid command scope")
	}
	ms := server.Limits.ReceiptMs
	if ms <= 0 || ms > duration.MaxMilliseconds {
		return ReplayPolicy{}, errors.New("invalid command retention")
	}
	return ReplayPolicy{scope: server.Scope, retention: time.Duration(ms) * time.Millisecond, now: now}, nil
}

// Scope names the Runtime store that the commands belong to.
func (p ReplayPolicy) Scope() string { return p.scope }

func (p ReplayPolicy) NewCommand() Command {
	return Command{ID: NewCommandID(), Until: p.now().UTC().Add(p.retention)}
}

func (p ReplayPolicy) Replayable(command Command) bool { return p.now().Before(command.Until) }
