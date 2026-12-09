package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const serverInstructions = "Remember and recall facts, decisions and preferences across sessions."

func run(ctx context.Context, data string) (err error) {
	db, err := sqlite.Open(ctx, filepath.Join(data, "memory.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.memory", Version: "3.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	if err := registerServer(server, db, sqlite.NewAgentMemoryStore(db), filesystem.DirectoryResolver{}); err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

func main() { backend.Main("memory", run) }
