package mcpconnector

import (
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/duration"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/jsonschema"
)

const (
	Namespace = "flame.external-mcp"
	Version   = "v3"
	Reference = Namespace + "." + Version
	Export    = "external-servers"
)

type Decision string

const (
	Applied     Decision = "applied"
	Conflict    Decision = "conflict"
	Busy        Decision = "busy"
	Unavailable Decision = "unavailable"
)

type Outcome string

const (
	Unconfirmed Outcome = "unconfirmed"
	Pending     Outcome = "pending"
	Succeeded   Outcome = "succeeded"
	Failed      Outcome = "failed"
	Denied      Outcome = "denied"
	Expired     Outcome = "expired"
	Canceled    Outcome = "canceled"
)
const AttemptRetentionSeconds = 600
const AuthorizationLifetime = 5 * time.Minute

// Zero leaves the handshake bounded only by its caller.
type HandshakeSeconds int64

func (s HandshakeSeconds) Valid() bool { return s >= 0 && int64(s) <= duration.MaxSeconds }

func (s HandshakeSeconds) Duration() time.Duration { return time.Duration(s) * time.Second }

func (HandshakeSeconds) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Minimum: new(0.0), Maximum: new(float64(duration.MaxSeconds))}
}

type Entry struct {
	Name     string `json:"name"`
	Revision string `json:"revision"`
	Settings
}

type Settings struct {
	LaunchGrant      string           `json:"launchGrant"`
	Enabled          bool             `json:"enabled"`
	Description      string           `json:"description"`
	HandshakeSeconds HandshakeSeconds `json:"handshakeSeconds"`
}

type Selector struct {
	Name string `json:"name,omitempty"`
}
type Directory struct {
	Entries []Entry `json:"entries"`
}

type Change struct {
	Name        string    `json:"name"`
	Expected    string    `json:"expected,omitempty"`
	Replacement *Settings `json:"replacement,omitempty"`
}

func (c Change) Valid() bool {
	if !identity.ValidMCPServerName(c.Name) {
		return false
	}
	e := c.Replacement
	if e == nil {
		return c.Expected != ""
	}
	return e.LaunchGrant != "" && e.HandshakeSeconds.Valid()
}

type StartDecision string

const (
	StartUnavailable StartDecision = "unavailable"
	StartRetired     StartDecision = "retired"
)

type Start struct {
	Name      string `json:"name"`
	Grant     string `json:"grant"`
	Epoch     string `json:"epoch"`
	AttemptID string `json:"attemptId"`
}
type Attempt struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Status     Outcome `json:"status"`
	StartedAt  string  `json:"startedAt"`
	FinishedAt string  `json:"finishedAt,omitempty"`
}
type Recovery struct {
	Epoch string `json:"epoch"`
}
type Request struct {
	ID    string `json:"id"`
	Epoch string `json:"epoch"`
}
type Completion struct {
	ID     string  `json:"id"`
	Epoch  string  `json:"epoch"`
	Status Outcome `json:"status"`
}
type AttemptResult struct {
	Attempt *Attempt `json:"attempt,omitempty"`
}

// The retained scalar decision carries its original revision or removal
// timestamp. Re-reading today's directory cannot reconstruct an old receipt.
func Saved(revision string) Decision { return Decision("saved:" + revision) }
func (d Decision) Revision() string {
	if revision, ok := strings.CutPrefix(string(d), "saved:"); ok {
		return revision
	}
	return ""
}
func Removed(at time.Time) Decision { return Decision("removed:" + at.UTC().Format(time.RFC3339Nano)) }
func (d Decision) Removal() (time.Time, bool) {
	text, ok := strings.CutPrefix(string(d), "removed:")
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	return at, err == nil && !at.IsZero()
}

func Started(at time.Time) StartDecision {
	return StartDecision("accepted:" + at.UTC().Format(time.RFC3339Nano))
}
func (d StartDecision) StartTime() (time.Time, bool) {
	text, ok := strings.CutPrefix(string(d), "accepted:")
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	return at, err == nil && !at.IsZero()
}

func InProgress(attempt string) StartDecision { return StartDecision("pending:" + attempt) }
func (d StartDecision) Active() string {
	if id, ok := strings.CutPrefix(string(d), "pending:"); ok {
		return id
	}
	return ""
}
