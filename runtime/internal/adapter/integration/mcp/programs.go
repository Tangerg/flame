package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"path/filepath"
	"runtime"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (p *Pool) Programs(ctx context.Context) ([]mcpapp.Program, error) {
	programs := make([]mcpapp.Program, 0, len(p.programs))
	for _, path := range p.programs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		programs = append(programs, hostProgram(path))
	}
	return programs, nil
}

func hostProgram(path string) mcpapp.Program {
	id := identity.DigestStrings("mcp-executable", path).String()
	program := mcpapp.Program{Program: mcpserver.Program{ID: id, Label: filepath.Base(path), Version: identity.DigestStrings(id, "unavailable").String()}, Path: path}
	version, err := programVersion(path)
	if err == nil {
		program.Enabled = true
		program.Version = version
	}
	return program
}

func programVersion(path string) (version string, err error) {
	file, info, err := filesystem.OpenFile(path, math.MaxInt64)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0 {
		return "", mcpserver.ErrLaunchForbidden
	}
	id, err := filesystem.FileID(file)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	if _, err := io.CopyN(digest, file, info.Size()); err != nil {
		return "", err
	}
	if err := filesystem.VerifyPathVersion(file, info, path); err != nil {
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
		current := hostProgram(path)
		if !current.Enabled || current.Program != process.Program {
			return mcpserver.ErrLaunchForbidden
		}
		if process.WorkspaceID != "" || process.Dir != "" {
			id, err := repository.DirectoryID(process.Dir)
			if err != nil || id != process.WorkspaceID {
				return mcpserver.ErrLaunchForbidden
			}
		}
		return nil
	}
	return mcpserver.ErrLaunchForbidden
}
