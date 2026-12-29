package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompiledBackendProjectionDoesNotRequireSDKSources(t *testing.T) {
	directory := t.TempDir()
	release := filepath.Join(directory, "node-release.json")
	expected := filepath.Join(directory, "expected")
	if err := os.WriteFile(release, []byte(`{"version":"24.22.1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runBackendProtocol([]string{"--node-release", release, "--directory", expected}); err != nil {
		t.Fatal(err)
	}
	name := "flame-sdk"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(directory, name)
	build := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-trimpath", "-o", executable, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build standalone protocol tool: %v\n%s", err, output)
	}
	actual := filepath.Join(directory, "actual")
	command := exec.CommandContext(t.Context(), executable, "backend-protocol", "--node-release", release, "--directory", actual)
	command.Dir = directory
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("project without SDK sources: %v\n%s", err, output)
	}
	for _, name := range []string{"protocol.generated.json", "tools.generated.ts"} {
		want, err := os.ReadFile(filepath.Join(expected, name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(actual, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("standalone %s differs from its compiled SDK", name)
		}
	}
	if err := runBackendProtocol([]string{"--source", directory, "--node-release", release, "--directory", actual}); err == nil {
		t.Fatal("a second checkout became a source of protocol facts")
	}
}
