package sideload_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/sideload"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
)

func TestLocalPackageUsesTheCLIHostWhenWorkspaceIsRemote(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	packageDirectory := filepath.Join(root, "portable-notes")
	if err := os.Mkdir(packageDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"$schema": "` + packagefile.ManifestSchema + `",
		"name": "portable-notes",
		"version": "2.1.0",
		"extensions": {
			"io.github.tangerg.flame": {"declaration": "runtime-only.json"},
			"io.github.tangerg.flame.cli": {
				"protocol": 2, "entry": "read-notes",
				"commands": [{"name": "portable-notes", "title": "Read notes"}]
			}
		}
	}`
	executable := `#!/bin/sh
set -eu
IFS= read -r request
case "$request" in
	*'"workspace":"/remote/workspace/portable-notes"'*) ;;
	*) exit 7 ;;
esac
local_directory=${request#*'"localDirectory":"'}
local_directory=${local_directory%%'"'*}
test -f "$local_directory/local-notes.txt"
test -f ./package-marker
printf '%s\n' '{"protocol":2,"message":"read local notes"}'
`
	manifestPath := filepath.Join(packageDirectory, packagefile.ManifestName)
	files := []struct {
		path, content string
		mode          os.FileMode
	}{
		{manifestPath, manifest, 0600},
		{filepath.Join(packageDirectory, "read-notes"), executable, 0700},
		{filepath.Join(packageDirectory, "package-marker"), "", 0600},
		{filepath.Join(root, "local-notes.txt"), "local notes", 0600},
	}
	for _, file := range files {
		if err := os.WriteFile(file.path, []byte(file.content), file.mode); err != nil {
			t.Fatal(err)
		}
	}
	discovered, err := extensions.Discover(t.Context(), sideload.New([]string{root}))
	if err != nil || len(discovered.Plugins) != 1 || len(discovered.Issues) != 0 {
		t.Fatalf("discover local packages: %+v, %v", discovered, err)
	}
	host := extensions.NewHost()
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	loaded, err := host.Activate(discovered.Plugins)
	if err != nil || len(loaded) != 1 || loaded[0].Phase != extensions.PluginLoaded {
		t.Fatalf("activate local package: %+v, %v", loaded, err)
	}
	statuses := host.Statuses()
	if len(statuses) != 1 || statuses[0].ID != "portable-notes" ||
		statuses[0].Version != "2.1.0" || statuses[0].Source != manifestPath {
		t.Fatalf("local package status = %+v", statuses)
	}
	commands := host.Commands()
	if len(commands) != 1 || commands[0].PluginID != statuses[0].ID {
		t.Fatalf("commands = %+v", commands)
	}
	result, err := commands[0].Command.Execute(t.Context(), extensions.CommandRequest{
		Workspace: "/remote/workspace/portable-notes", LocalDirectory: root,
	})
	if err != nil || result.Message != "read local notes" {
		t.Fatalf("local command = %+v, %v", result, err)
	}
	if err := host.Unload("portable-notes"); err != nil || len(host.Commands()) != 0 {
		t.Fatalf("unload local package: commands %v, %v", host.Commands(), err)
	}

	missingEntry := strings.Replace(manifest, `"entry": "read-notes"`, `"entry": "read-notes "`, 1)
	if err := os.WriteFile(manifestPath, []byte(missingEntry), 0600); err != nil {
		t.Fatal(err)
	}
	discovered, err = extensions.Discover(t.Context(), sideload.New([]string{root}))
	if err != nil || len(discovered.Plugins) != 0 || len(discovered.Issues) != 1 {
		t.Fatalf("package with a different entry = %+v, %v", discovered, err)
	}
}
