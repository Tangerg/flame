package main

import (
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func declare(data string) (backend.Unit, error) {
	profiles, err := readAgents(os.Getenv("OPENCODE_EXECUTABLE"), os.Getenv("FLAME_ACP_AGENTS"))
	if err != nil {
		return backend.Unit{}, err
	}
	return newUnit(data, profiles)
}

func main() { backend.Main(declare) }
