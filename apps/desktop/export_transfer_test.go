package main

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

type selectedExportDestination string

func (d selectedExportDestination) ChooseFileDestination(string) (string, error) {
	return string(d), nil
}

func beginExport(t *testing.T, destination string, size int) (*DesktopHost, string) {
	t.Helper()
	host := &DesktopHost{shell: &nativeShell{exports: selectedExportDestination(destination)}}
	t.Cleanup(func() {
		if err := host.transfer.abort(); err != nil {
			t.Error(err)
		}
	})
	id, err := host.BeginFileSave(filepath.Base(destination), size)
	if err != nil || id == "" {
		t.Fatalf("begin export = %q, %v", id, err)
	}
	return host, id
}

func requireDesktopFailure(t *testing.T, err error, code bridge.FailureCode) {
	t.Helper()
	if failure, ok := errors.AsType[*bridge.DesktopFailure](err); !ok || failure.Code != code {
		t.Fatalf("desktop failure = %v, want %s", err, code)
	}
}

func TestExportPublishesCompleteFilesUnderOneTransfer(t *testing.T) {
	for _, test := range []struct {
		name, content string
		replace       bool
	}{
		{name: "new_file", content: "new export"},
		{name: "empty_replacement", replace: true},
		{name: "nonempty_replacement", content: "new export", replace: true},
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
			host, id := beginExport(t, destination, len(test.content))
			_, busy := host.BeginFileSave(filename, 1)
			requireDesktopFailure(t, busy, bridge.SaveBusy)
			for offset := 0; offset < len(test.content); offset += 4 {
				chunk := test.content[offset:min(offset+4, len(test.content))]
				encoded := base64.StdEncoding.EncodeToString([]byte(chunk))
				if err := host.AppendFileSave(id, offset, encoded); err != nil {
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
		{name: "new_destination"},
		{name: "existing_destination", original: "original"},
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
			host, id := beginExport(t, destination, len(contents))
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

func TestRejectedChunkRevokesOnlyItsOwnFileSave(t *testing.T) {
	const name = "export.txt"
	const original = "previous export"
	const valid = "eA=="
	for _, test := range []struct {
		name   string
		offset int
		data   string
		code   bridge.FailureCode
	}{
		{"repeated_offset", 0, valid, bridge.OffsetInvalid},
		{"corrupt_data", 1, "bad!", bridge.InvalidArgs},
		{"empty_chunk", 1, "", bridge.InvalidArgs},
		{"excess_bytes", 1, valid, bridge.ChunkTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			destination := filepath.Join(directory, name)
			if err := os.WriteFile(destination, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			host, id := beginExport(t, destination, 1)
			if err := host.AppendFileSave(id, 0, valid); err != nil {
				t.Fatal(err)
			}
			requireDesktopFailure(t, host.AppendFileSave(id, test.offset, test.data), test.code)
			if err := host.FinishFileSave(id); !errors.Is(err, errUnownedExport) {
				t.Errorf("failed transfer could publish its staged bytes: %v", err)
			}
			if data, err := os.ReadFile(destination); err != nil || string(data) != original {
				t.Fatalf("failed export changed destination to %q: %v", data, err)
			}
			if entries, err := os.ReadDir(directory); err != nil || len(entries) != 1 {
				t.Fatalf("staged bytes after rejection: %v, %v", entries, err)
			}
			next, err := host.BeginFileSave(name, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := host.AppendFileSave(id, 0, valid); !errors.Is(err, errUnownedExport) {
				t.Fatalf("stale chunk: %v", err)
			}
			requireDesktopFailure(t, host.CancelFileSave(id), bridge.SaveMissing)
			if err := host.FinishFileSave(next); err != nil {
				t.Fatalf("stale chunk interrupted new export: %v", err)
			}
		})
	}
}

func TestExportDoesNotPublishATruncatedStagingFile(t *testing.T) {
	directory := t.TempDir()
	const name = "export.txt"
	destination := filepath.Join(directory, name)
	host, id := beginExport(t, destination, 2)
	if err := host.AppendFileSave(id, 0, "eHk="); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatalf("staged export: %v, %v", entries, err)
	}
	if err := os.Truncate(filepath.Join(directory, entries[0].Name()), 1); err != nil {
		t.Fatal(err)
	}
	requireDesktopFailure(t, host.FinishFileSave(id), bridge.SizeMismatch)
	if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Fatalf("incomplete export: %v, %v", entries, err)
	}
}

func TestFileSaveLeavesReplacementAtStagingPathUntouched(t *testing.T) {
	for _, action := range []string{"finish", "cancel"} {
		t.Run(action, func(t *testing.T) {
			directory := t.TempDir()
			const name = "export.txt"
			destination := filepath.Join(directory, name)
			host, id := beginExport(t, destination, 1)
			if err := host.AppendFileSave(id, 0, "eA=="); err != nil {
				t.Fatal(err)
			}
			files, err := os.ReadDir(directory)
			if err != nil || len(files) != 1 {
				t.Fatalf("staged export: %v, %v", files, err)
			}
			stage := filepath.Join(directory, files[0].Name())
			replacement := filepath.Join(directory, "replacement")
			if err := os.WriteFile(replacement, []byte("y"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(replacement, stage); err != nil {
				t.Fatal(err)
			}
			if action == "finish" {
				if err := host.FinishFileSave(id); err == nil {
					t.Error("published a different file")
				}
			} else if err := host.CancelFileSave(id); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("unexpected destination: %v", err)
			}
			if data, err := os.ReadFile(stage); err != nil || string(data) != "y" {
				t.Fatalf("replacement was moved or discarded: %q, %v", data, err)
			}
		})
	}
}

func TestExportLimitsRawChunkSizeEvenWithSameEncodedLength(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "export.txt")
	content := make([]byte, bridge.MaximumExportChunkBytes+1)
	host, id := beginExport(t, destination, len(content))
	requireDesktopFailure(t, host.AppendFileSave(id, 0, base64.StdEncoding.EncodeToString(content)), bridge.ChunkTooLarge)
	requireDesktopFailure(t, host.FinishFileSave(id), bridge.SaveMissing)
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oversized export: %v", err)
	}
	next, err := host.BeginFileSave(filepath.Base(destination), len(content))
	if err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < len(content); offset += bridge.MaximumExportChunkBytes {
		chunk := content[offset:min(offset+bridge.MaximumExportChunkBytes, len(content))]
		if err := host.AppendFileSave(next, offset, base64.StdEncoding.EncodeToString(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if err := host.FinishFileSave(next); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(destination); err != nil || info.Size() != int64(len(content)) {
		t.Fatalf("complete export: %v, %v", info, err)
	}
}

func TestCanceledExportReleasesItsHandleBeforeCleanup(t *testing.T) {
	const name = "export.txt"
	dir := filepath.Join(t.TempDir(), "documents")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	host, first := beginExport(t, filepath.Join(dir, name), 0)
	// Make the staging path inaccessible without removing the original file.
	if err := os.Rename(dir, dir+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cancelErr := host.CancelFileSave(first)
	stale := host.CancelFileSave(first)
	_, blocked := host.BeginFileSave(name, 0)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+".saved", dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := errors.AsType[*os.PathError](cancelErr); !ok {
		t.Errorf("cancel hid the cleanup error: %v", cancelErr)
	}
	if _, ok := errors.AsType[*os.PathError](blocked); !ok {
		t.Errorf("new export should report pending cleanup: %v", blocked)
	}
	next, err := host.BeginFileSave(name, 0)
	if err != nil || next == "" {
		t.Fatalf("begin after restoring access = %q, %v", next, err)
	}
	requireDesktopFailure(t, stale, bridge.SaveMissing)
	requireDesktopFailure(t, host.CancelFileSave(first), bridge.SaveMissing)
	if err := host.FinishFileSave(next); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("export directory = %v, %v", entries, err)
	}
}
