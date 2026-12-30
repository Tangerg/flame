package main

import (
	json "encoding/json/v2"
	"errors"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

const maxAgentsConfigBytes = 1 << 20

func declare(data string) (backend.Unit, error) {
	var specs []agentSpec
	if raw, configured := os.LookupEnv("A2A_AGENTS"); configured {
		if len(raw) > maxAgentsConfigBytes {
			return backend.Unit{}, errors.New("a2a: A2A_AGENTS exceeds the configuration limit")
		}
		if err := json.Unmarshal([]byte(raw), &specs, json.RejectUnknownMembers(true)); err != nil || specs == nil {
			return backend.Unit{}, errors.New("a2a: A2A_AGENTS must be a valid agent configuration array")
		}
	}
	return newUnit(data, specs)
}

func main() { backend.Main(declare) }
