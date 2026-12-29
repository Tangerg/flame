package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"runtime"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (p *Pool) Programs(ctx context.Context) ([]mcpapp.Program, error) {
	programs := make([]mcpapp.Program, 0, len(p.programs))
	for _, path := range p.programs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		programs = append(programs, hostProgram(ctx, path))
	}
	return programs, nil
}

func hostProgram(ctx context.Context, path string) mcpapp.Program {
	id := identity.DigestStrings("mcp-executable", path).String()
	program := mcpapp.Program{Program: mcpserver.Program{ID: id, Label: filepath.Base(path), Version: identity.DigestStrings(id, "unavailable").String()}, Path: path}
	version, err := programVersion(ctx, path)
	if err == nil {
		program.Enabled = true
		program.Version = version
	}
	return program
}

func programVersion(ctx context.Context, path string) (version string, err error) {
	file, err := filesystem.At(path).Open(filesystem.AnySize)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if runtime.GOOS != "windows" && file.Info().Mode().Perm()&0o111 == 0 {
		return "", mcpserver.ErrLaunchForbidden
	}
	id, err := file.ID()
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	if err := file.CopyTo(ctx, digest); err != nil {
		return "", err
	}
	return identity.DigestStrings(id, hex.EncodeToString(digest.Sum(nil))).String(), nil
}

// Grants survive restarts. Recheck the allowlist and both filesystem identities
// when resolving a live launch, including automatic restoration.
func (p *Pool) CheckLaunch(ctx context.Context, server mcpserver.Server) error {
	process, ok := server.Connection.(mcpserver.StdioConnection)
	if !ok {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, path := range p.programs {
		if path != process.Command {
			continue
		}
		current := hostProgram(ctx, path)
		if !current.Enabled || current.Program != process.Program {
			return mcpserver.ErrLaunchForbidden
		}
		if process.WorkspaceID != "" || process.Dir != "" {
			id, err := directoryid.Of(process.Dir)
			if err != nil || id != process.WorkspaceID {
				return mcpserver.ErrLaunchForbidden
			}
		}
		return nil
	}
	return mcpserver.ErrLaunchForbidden
}
