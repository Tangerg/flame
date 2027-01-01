package main

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

const toolSummary = "Read the files, records and other resources that connected MCP servers offer."

func main() { backend.Main(newUnit) }

func newUnit(string) (backend.Unit, error) {
	return backend.Unit{Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
		tools, err := reader{setup.Runtime}.tools()
		return backend.Prepared{ToolSummary: toolSummary, Tools: tools}, err
	}}, nil
}
