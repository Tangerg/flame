package authoring

import (
	"encoding/hex"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const commandIDPrefix = "cli_"

const CommandIDEntropyBytes = 16

type CommandID string

func NewCommandID(entropy [CommandIDEntropyBytes]byte) CommandID {
	return CommandID(commandIDPrefix + hex.EncodeToString(entropy[:]))
}

func (c CommandID) Validate() error { return protocol.ValidateIdempotencyKey(string(c)) }
