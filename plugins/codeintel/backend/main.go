package main

import (
	json "encoding/json/v2"
	"errors"
	"os"

	"github.com/Tangerg/flame/plugins/codeintel/internal/lsp"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func declare(_ string) (backend.Unit, error) {
	var servers []lsp.ServerSpec
	if raw, configured := os.LookupEnv("LSP_SERVERS"); configured {
		if err := json.Unmarshal([]byte(raw), &servers, json.RejectUnknownMembers(true)); err != nil {
			return backend.Unit{}, errors.New("code intelligence: LSP_SERVERS must be a valid server array")
		}
		if servers == nil {
			return backend.Unit{}, errors.New("code intelligence: LSP_SERVERS must be an array")
		}
	} else {
		servers = lsp.DefaultServers()
	}
	var prettierWorkspaces []string
	if raw, configured := os.LookupEnv("PRETTIER_WORKSPACES"); configured {
		if err := json.Unmarshal([]byte(raw), &prettierWorkspaces); err != nil || prettierWorkspaces == nil {
			return backend.Unit{}, errors.New("code intelligence: PRETTIER_WORKSPACES must be an array of absolute workspace paths")
		}
	}
	formatting, err := newFormatter(prettierWorkspaces)
	if err != nil {
		return backend.Unit{}, err
	}
	return newUnit(servers, formatting)
}

func main() { backend.Main(declare) }
