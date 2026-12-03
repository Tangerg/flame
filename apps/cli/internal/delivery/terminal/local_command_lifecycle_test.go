//go:build unix

package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/sideload"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
)

func TestTerminalLocalCommandsFollowPluginAndSessionLifetimes(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"worker", "neighbor"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		manifest := fmt.Sprintf(`{"$schema":%q,"name":%q,"version":"1.0.0","extensions":{
			"io.github.tangerg.flame.cli":{"protocol":2,"entry":"hold","commands":[{"name":%q,"title":"Hold","timeoutSeconds":60}]}}}`,
			packagefile.ManifestSchema, name, name)
		if err := os.WriteFile(filepath.Join(dir, packagefile.ManifestName), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "hold"), []byte("#!/bin/sh\nread -r request\n: > running.$$\nexec sleep 60\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	connection, source := openSessionNavigationRuntime(t)
	config := sessionNavigationConfig(connection, connection, source)
	config.PluginSources = []extensions.Source{sideload.New([]string{root})}
	host, stop, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	start := func(name string) int {
		t.Helper()
		invokeTerminalAction(t, host, "/"+name)
		var pid int
		waitForTerminalState(t, ctx, name+" process", func() (bool, error) {
			files, err := filepath.Glob(filepath.Join(root, name, "running.*"))
			if err != nil || len(files) == 0 {
				return false, err
			}
			pid, err = strconv.Atoi(strings.TrimPrefix(filepath.Base(files[0]), "running."))
			if err != nil {
				return false, err
			}
			return true, os.Remove(files[0])
		})
		return pid
	}
	waitForExit := func(pid int) {
		t.Helper()
		waitForTerminalState(t, ctx, fmt.Sprintf("process %d to exit", pid), func() (bool, error) {
			err := syscall.Kill(pid, 0)
			if errors.Is(err, syscall.ESRCH) {
				return true, nil
			}
			return false, err
		})
	}
	first := start("worker")
	second := start("worker")
	neighbor := start("neighbor")
	invokeTerminalAction(t, host, "/unload worker")
	waitForExit(first)
	waitForExit(second)
	if err := syscall.Kill(neighbor, 0); err != nil {
		t.Fatalf("unloading worker stopped its neighbor: %v", err)
	}
	invokeTerminalAction(t, host, "/fork Next session")
	host.Shows(t, "session · Next session")
	waitForExit(neighbor)
	last := start("neighbor")
	stop()
	waitForExit(last)
}
