package mcpconnector

import (
	"math"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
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
	Unavailable Decision = "unavailable"
)

type Outcome string

const (
	Unconfirmed Outcome = "unconfirmed"
	Pending     Outcome = "pending"
	Succeeded   Outcome = "succeeded"
	Failed      Outcome = "failed"
	Canceled    Outcome = "canceled"
)
const AttemptRetentionSeconds = 600

const MaximumHandshakeSeconds = math.MaxInt64 / int64(time.Second)

// Zero leaves the handshake bounded only by its caller.
type HandshakeSeconds int64

func (s HandshakeSeconds) Valid() bool { return s >= 0 && int64(s) <= MaximumHandshakeSeconds }

func (s HandshakeSeconds) Duration() time.Duration { return time.Duration(s) * time.Second }

func (HandshakeSeconds) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Minimum: new(0.0), Maximum: new(float64(MaximumHandshakeSeconds))}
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
	StartAccepted    StartDecision = "accepted"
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
