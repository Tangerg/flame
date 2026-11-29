package main

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/frame/distribution"
	framevalue "github.com/Tangerg/frame/value"
)

func authorSource(t *testing.T) string {
	t.Helper()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), []byte(`{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"example.documents","version":"1"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "document.txt"), []byte("original document"), 0600); err != nil {
		t.Fatal(err)
	}
	return source
}

func TestCommandPublishesOneNeutralIdentityWithoutExecutingCode(t *testing.T) {
	source := authorSource(t)
	archive := filepath.Join(t.TempDir(), "plugin.zip")
	var output bytes.Buffer
	if err := run([]string{"--source", source, "--archive", archive}, &output); err != nil {
		t.Fatal(err)
	}
	var identity struct {
		Release framevalue.Digest `json:"release"`
	}
	if err := json.Unmarshal(output.Bytes(), &identity); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := distribution.VerifyArchive(t.Context(), archive, framevalue.Hash(data), distribution.DefaultLimits())
	if err != nil || verified.Digest != identity.Release || len(verified.Manifest.Units) != 0 {
		t.Fatalf("neutral release projection: %+v, %v", verified, err)
	}
	if err := run([]string{"--source", source, "--archive", archive}, &output); err == nil {
		t.Fatal("a completed release was overwritten")
	}
	actual, err := os.ReadFile(archive)
	if err != nil || !bytes.Equal(actual, data) {
		t.Fatalf("original archive changed after refusal: %v", err)
	}
}

func TestArchivePublicationKeepsACompetingDestination(t *testing.T) {
	source, err := filepath.EvalSymlinks(authorSource(t))
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "release.zip")
	stage, err := stageArchive(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stage.discard(); err != nil {
			t.Error(err)
		}
	})
	if _, err := stage.file.WriteString("staged release"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("publication visible before completion: %v", err)
	}
	const published = "release from another publisher"
	if err := os.WriteFile(destination, []byte(published), 0600); err != nil {
		t.Fatal(err)
	}
	if err := stage.publish(); !errors.Is(err, os.ErrExist) {
		t.Fatalf("publication over a competing file: %v", err)
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != published {
		t.Fatalf("competing release changed: %q, %v", got, err)
	}
}
