package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"

	"github.com/Tangerg/flame/plugins/codeintel/internal/lsp"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, _ string) error {
	var servers []lsp.ServerSpec
	if raw, configured := os.LookupEnv("LSP_SERVERS"); configured {
		if err := json.Unmarshal([]byte(raw), &servers, json.RejectUnknownMembers(true)); err != nil {
			return errors.New("code intelligence: LSP_SERVERS must be a valid server array")
		}
		if servers == nil {
			return errors.New("code intelligence: LSP_SERVERS must be an array")
		}
	} else {
		servers = lsp.DefaultServers()
	}
	var prettierWorkspaces []string
	if raw, configured := os.LookupEnv("PRETTIER_WORKSPACES"); configured {
		if err := json.Unmarshal([]byte(raw), &prettierWorkspaces); err != nil || prettierWorkspaces == nil {
			return errors.New("code intelligence: PRETTIER_WORKSPACES must be an array of absolute workspace paths")
		}
	}
	formatting, err := newFormatter(prettierWorkspaces)
	if err != nil {
		return err
	}
	unit, err := newUnit(servers, formatting)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main(run) }
