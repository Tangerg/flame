package main

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type selectedExportDestination string

func (p selectedExportDestination) ChooseFileDestination(string) (string, error) {
	return string(p), nil
}

func TestExportPublishesCompleteFilesUnderOneTransfer(t *testing.T) {
	for _, test := range []struct {
		name, content string
		replace       bool
	}{
		{name: "new file", content: "new export"},
		{name: "empty replacement", replace: true},
		{name: "nonempty replacement", content: "new export", replace: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			const filename = "export.txt"
			const oldContent = "previous export"
			directory := t.TempDir()
			destination := filepath.Join(directory, filename)
			if test.replace {
				if err := os.WriteFile(destination, []byte(oldContent), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			host := DesktopHost{shell: &nativeShell{exports: selectedExportDestination(destination)}}
			t.Cleanup(func() {
				if err := host.transfer.abort(); err != nil {
					t.Error(err)
				}
			})
			id, err := host.BeginFileSave(filename, len(test.content))
			if err != nil || id == "" {
				t.Fatalf("begin export = %q, %v", id, err)
			}
			if _, err := host.BeginFileSave(filename, 1); err == nil {
				t.Fatal("admitted another export during the first transfer")
			}
			if test.content != "" {
				encoded := base64.StdEncoding.EncodeToString([]byte(test.content))
				if err := host.AppendFileSave(id, 0, encoded); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(destination)
			if test.replace && (err != nil || string(before) != oldContent) {
				t.Fatalf("destination before commit = %q, %v", before, err)
			}
			if !test.replace && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("destination before commit = %q, %v", before, err)
			}
			if err := host.FinishFileSave(id); err != nil {
				t.Fatal(err)
			}
			published, err := os.ReadFile(destination)
			if err != nil || string(published) != test.content {
				t.Fatalf("published export = %q, %v, want %q", published, err, test.content)
			}
			entries, err := os.ReadDir(directory)
			if err != nil || len(entries) != 1 {
				t.Fatalf("export directory = %v, %v, want only the published file", entries, err)
			}
		})
	}
}

func TestExportKeepsDestinationChangedDuringTransfer(t *testing.T) {
	for _, test := range []struct{ name, original string }{
		{name: "new destination"},
		{name: "existing destination", original: "original"},
	} {
		t.Run(test.name, func(t *testing.T) {
			const filename = "export.txt"
			const contents = "staged export"
			const edited = "saved while the export was in progress"
			directory := t.TempDir()
			destination := filepath.Join(directory, filename)
			if test.original != "" {
				if err := os.WriteFile(destination, []byte(test.original), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			host := DesktopHost{shell: &nativeShell{exports: selectedExportDestination(destination)}}
			t.Cleanup(func() {
				if err := host.transfer.abort(); err != nil {
					t.Error(err)
				}
			})
			id, err := host.BeginFileSave(filename, len(contents))
			if err != nil || id == "" {
				t.Fatalf("begin export = %q, %v", id, err)
			}
			encoded := base64.StdEncoding.EncodeToString([]byte(contents))
			if err := host.AppendFileSave(id, 0, encoded); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(destination, []byte(edited), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := host.FinishFileSave(id); !errors.Is(err, errExportDestinationChanged) {
				t.Errorf("finish export = %v, want %v", err, errExportDestinationChanged)
			}
			remaining, err := os.ReadFile(destination)
			if err != nil || string(remaining) != edited {
				t.Fatalf("destination after finish = %q, %v, want %q", remaining, err, edited)
			}
			entries, err := os.ReadDir(directory)
			if err != nil || len(entries) != 1 {
				t.Fatalf("export directory = %v, %v, want only the edited file", entries, err)
			}
		})
	}
}
