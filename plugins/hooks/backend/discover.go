package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func discover(ctx context.Context, input hookprovider.Discovery) ([]hook.Hook, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	cascade := hookCascade{seen: make(map[string]struct{})}
	if input.Home != "" {
		if err := cascade.add(ctx, filepath.Join(input.Home, hook.ConfigurationPath), hook.ScopeGlobal); err != nil {
			return nil, err
		}
	}
	if input.IncludeRepository {
		for _, dir := range projectChain(filepath.Clean(input.CWD), filepath.Clean(input.RepositoryRoot)) {
			if err := cascade.add(ctx, filepath.Join(dir, hook.ConfigurationPath), hook.ScopeRepository); err != nil {
				return nil, err
			}
		}
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	return cascade.hooks, nil
}

type hookCascade struct {
	hooks []hook.Hook
	seen  map[string]struct{}
}

func (c *hookCascade) add(ctx context.Context, path string, scope hook.Scope) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	abs := filepath.Clean(path)
	if _, dup := c.seen[abs]; dup {
		return nil
	}
	c.seen[abs] = struct{}{}
	rules, err := loadRules(ctx, abs)
	if err == nil {
		err = hook.ValidateHookCascade(len(c.hooks) + len(rules))
	}
	if interrupted := frame.ContextError(ctx); interrupted != nil {
		return interrupted
	}
	if err != nil {
		return &frame.Refusal{Code: hookprovider.InvalidConfigurationCode, Message: fmt.Sprintf("%s: %v", abs, err)}
	}
	for _, rule := range rules {
		rule.Scope = scope
		rule.Source = abs
		c.hooks = append(c.hooks, rule)
	}
	return nil
}

func projectChain(cwd, root string) []string {
	chain := []string{cwd}
	for dir := cwd; dir != root; {
		dir = filepath.Dir(dir)
		chain = append(chain, dir)
	}
	slices.Reverse(chain)
	return chain
}

type hooksFile struct {
	Hooks []hookWire `json:"hooks"`
}

type hookWire struct {
	Event         hook.Event         `json:"event"`
	Matcher       string             `json:"matcher,omitempty"`
	Command       string             `json:"command,omitempty"`
	Inject        string             `json:"inject,omitempty"`
	TimeoutMillis int                `json:"timeoutMillis,omitzero"`
	FailurePolicy hook.FailurePolicy `json:"failurePolicy,omitempty"`
}

func (h hookWire) rule() hook.Hook {
	return hook.Hook{
		Event: h.Event, Matcher: h.Matcher, Command: h.Command,
		Inject: h.Inject, TimeoutMillis: h.TimeoutMillis, FailurePolicy: h.FailurePolicy,
	}
}

func loadRules(ctx context.Context, path string) ([]hook.Hook, error) {
	data, err := readConfiguration(ctx, path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	var file hooksFile
	err = framevalue.DecodeValue(data, &file, "document")
	if syntax, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		line := 1 + bytes.Count(data[:syntax.ByteOffset], []byte("\n"))
		return nil, fmt.Errorf("line %d: %w", line, syntax.Err)
	}
	if shape, ok := errors.AsType[*framevalue.ShapeError](err); ok {
		return nil, shape
	}
	if err != nil {
		return nil, err
	}
	if err := hook.ValidateHooksPerFile(len(file.Hooks)); err != nil {
		return nil, err
	}
	rules := make([]hook.Hook, len(file.Hooks))
	for index, wire := range file.Hooks {
		rules[index] = wire.rule()
		if err := rules[index].Validate(); err != nil {
			return nil, fmt.Errorf("at \"/hooks/%d\": %w", index, err)
		}
	}
	return rules, nil
}

// readConfiguration returns no bytes when the file does not exist.
func readConfiguration(ctx context.Context, path string) (_ []byte, returned error) {
	handle, opened, err := filesystem.OpenFile(path, hook.MaxConfigurationFileBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, handle.Close()) }()
	reader, err := capture.NewReader(ctx, handle)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(reader, hook.MaxConfigurationFileBytes+1))
	if err := errors.Join(
		err,
		hook.ValidateConfigurationFileSize(int64(len(data))),
		filesystem.VerifyPathVersion(handle, opened, path),
	); err != nil {
		return nil, err
	}
	return data, nil
}
