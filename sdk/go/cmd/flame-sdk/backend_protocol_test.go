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
	expected := filepath.Join(directory, "expected.json")
	expectedMCP := filepath.Join(directory, "expected-mcp.json")
	if err := os.WriteFile(release, []byte(`{"version":"24.22.1"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runBackendProtocol([]string{"--node-release", release, "--out", expected, "--mcp-out", expectedMCP}); err != nil {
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
	actual := filepath.Join(directory, "actual.json")
	actualMCP := filepath.Join(directory, "actual-mcp.json")
	command := exec.CommandContext(t.Context(), executable, "backend-protocol", "--node-release", release, "--out", actual, "--mcp-out", actualMCP)
	command.Dir = directory
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("project without SDK sources: %v\n%s", err, output)
	}
	for _, pair := range [][2]string{{expected, actual}, {expectedMCP, actualMCP}} {
		want, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("standalone protocol projection %s differs from its compiled SDK", filepath.Base(pair[1]))
		}
	}
	if err := runBackendProtocol([]string{"--source", directory, "--node-release", release, "--out", actual, "--mcp-out", actualMCP}); err == nil {
		t.Fatal("a second checkout became a source of protocol facts")
	}
}
