package sideload

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/packages/go-sdk/capture"
	"github.com/Tangerg/flame/packages/go-sdk/procgroup"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

const (
	commandProtocolVersion  = 2
	maxCommandOutputBytes   = 1 << 20
	maxCommandMessageBytes  = 4096
	maxCommandArgumentBytes = 64 << 10
	maxCommandPathBytes     = 32 << 10
	maxCommandRequestBytes  = 128 << 10
)

type executableCommand struct {
	pluginID  string
	command   string
	source    executableSource
	directory string
	timeout   time.Duration
}

type commandRequest struct {
	Protocol       int    `json:"protocol"`
	PluginID       string `json:"pluginId"`
	Command        string `json:"command"`
	Argument       string `json:"argument,omitzero"`
	Workspace      string `json:"workspace"`
	LocalDirectory string `json:"localDirectory"`
	SessionID      string `json:"sessionId"`
}

type commandResponse struct {
	Protocol int    `json:"protocol"`
	Message  string `json:"message"`
}

func (e executableCommand) Execute(ctx context.Context, request extensions.CommandRequest) (extensions.CommandResult, error) {
	if err := validateCommandRequest(request); err != nil {
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s request: %w", e.pluginID, e.command, err)
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	payload, err := json.Marshal(commandRequest{
		Protocol: commandProtocolVersion, PluginID: e.pluginID, Command: e.command,
		Argument: request.Argument, Workspace: request.Workspace, SessionID: request.SessionID,
		LocalDirectory: request.LocalDirectory,
	})
	if err != nil {
		return extensions.CommandResult{}, fmt.Errorf("encode plugin command request: %w", err)
	}
	if len(payload) > maxCommandRequestBytes {
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s request exceeds %d bytes", e.pluginID, e.command, maxCommandRequestBytes)
	}
	privateDir, err := os.MkdirTemp("", "flame-terminal-command-")
	if err != nil {
		return extensions.CommandResult{}, fmt.Errorf("create private command directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(privateDir) }()
	entry, err := e.source.stage(privateDir)
	if err != nil {
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s: %w", e.pluginID, e.command, err)
	}
	// #nosec G204 -- stage verified the private executable against the discovery digest.
	process := exec.CommandContext(ctx, entry)
	// A command may spawn helpers; cancellation must reach its whole tree.
	procgroup.Prepare(process)
	process.Cancel = func() error { return procgroup.Stop(process) }
	process.WaitDelay = processWaitDelay
	process.Dir = e.directory
	process.Env = commandEnvironment(e.pluginID, e.command)
	process.Stdin = bytes.NewReader(append(payload, '\n'))
	stdout, stderr := capture.NewWriter(maxCommandOutputBytes), capture.NewWriter(maxCommandOutputBytes)
	process.Stdout, process.Stderr = stdout, stderr
	if err := process.Run(); err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s: %w", e.pluginID, e.command, cause)
		}
		detail := strings.TrimSpace(stderr.Diagnostic())
		if detail == "" {
			detail = err.Error()
		}
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s failed: %s", e.pluginID, e.command, detail)
	}
	if stdout.Truncated() || stderr.Truncated() {
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s exceeded the %d-byte output limit", e.pluginID, e.command, maxCommandOutputBytes)
	}
	return decodeCommandResponse(e.pluginID, e.command, stdout.Bytes())
}

func validateCommandRequest(request extensions.CommandRequest) error {
	switch {
	case len(request.Argument) > maxCommandArgumentBytes:
		return fmt.Errorf("argument exceeds %d bytes", maxCommandArgumentBytes)
	case len(request.Workspace) > maxCommandPathBytes:
		return fmt.Errorf("workspace exceeds %d bytes", maxCommandPathBytes)
	case len(request.LocalDirectory) > maxCommandPathBytes:
		return fmt.Errorf("local directory exceeds %d bytes", maxCommandPathBytes)
	case !filepath.IsAbs(request.LocalDirectory):
		return errors.New("local directory is not absolute")
	}
	if request.SessionID != "" {
		if err := protocol.ValidateSessionID(request.SessionID); err != nil {
			return fmt.Errorf("session id: %w", err)
		}
	}
	return nil
}

func commandEnvironment(pluginID, command string) []string {
	keys := []string{"PATH", "LANG", "LC_ALL", "LC_CTYPE", "TMPDIR", "TMP", "TEMP"}
	if runtime.GOOS == "windows" {
		keys = append(keys, "SystemRoot", "ComSpec", "PATHEXT", "USERPROFILE")
	}
	environment := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		lookup := key
		if runtime.GOOS == "windows" {
			lookup = strings.ToUpper(key)
		}
		if _, duplicate := seen[lookup]; duplicate {
			continue
		}
		seen[lookup] = struct{}{}
		if value, ok := os.LookupEnv(key); ok {
			environment = append(environment, key+"="+value)
		}
	}
	return append(environment,
		"FLAME_PLUGIN_PROTOCOL="+strconv.Itoa(commandProtocolVersion),
		"FLAME_PLUGIN_ID="+pluginID,
		"FLAME_PLUGIN_COMMAND="+command,
	)
}

func decodeCommandResponse(pluginID, command string, output []byte) (extensions.CommandResult, error) {
	var response commandResponse
	if err := json.Unmarshal(output, &response, json.RejectUnknownMembers(true)); err != nil {
		return extensions.CommandResult{}, fmt.Errorf("decode plugin %s command /%s response: %w", pluginID, command, err)
	}
	if response.Protocol != commandProtocolVersion {
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s responded with protocol %d, want %d", pluginID, command, response.Protocol, commandProtocolVersion)
	}
	message := strings.TrimSpace(response.Message)
	if len(message) > maxCommandMessageBytes {
		return extensions.CommandResult{}, fmt.Errorf("plugin %s command /%s message exceeds %d bytes", pluginID, command, maxCommandMessageBytes)
	}
	return extensions.CommandResult{Message: message}, nil
}
