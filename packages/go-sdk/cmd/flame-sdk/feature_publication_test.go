package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFeaturePublicationStagesEveryArtifactBeforeReplacingOutputs(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "compiled.json")
	target := filepath.Join(directory, "published.json")
	other := filepath.Join(directory, "other.ts")
	for _, file := range []struct{ path, contents string }{
		{source, "compiled capability"},
		{target, "previous capability"},
	} {
		if err := os.WriteFile(file.path, []byte(file.contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	err := publishFeatureArtifacts([]featureArtifact{
		{source: source, target: target},
		{source: filepath.Join(directory, "missing.ts"), target: other},
	})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing staged artifact returned %v", err)
	}
	bytes, err := os.ReadFile(target)
	if err != nil || string(bytes) != "previous capability" {
		t.Fatalf("failed generation changed the previous output: %q, %v", bytes, err)
	}
	if _, err := os.Lstat(other); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed generation created another output: %v", err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 2 {
		t.Fatalf("failed generation left temporary artifacts: entries=%v, err=%v", entries, err)
	}
}

func TestFeaturePublicationRefusesTwoOwnersForAnAliasedOutput(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "published")
	if err := os.Mkdir(output, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(directory, "alias")
	if err := os.Symlink(output, alias); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links are unavailable: %v", err)
		}
		t.Fatal(err)
	}
	source := filepath.Join(directory, "compiled.json")
	if err := os.WriteFile(source, []byte("compiled capability"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishFeatureArtifacts([]featureArtifact{
		{source: source, target: filepath.Join(output, "schema.json")},
		{source: source, target: filepath.Join(alias, "schema.json")},
	}); err == nil {
		t.Fatal("two names for one physical output were accepted")
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("conflicting publication changed its target: entries=%v, err=%v", entries, err)
	}
}
