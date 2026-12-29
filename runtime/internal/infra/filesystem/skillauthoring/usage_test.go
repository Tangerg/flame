//go:build darwin || linux

package skillauthoring

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
)

func TestShortUsageWritePreservesTheSkillLibrary(t *testing.T) {
	// The write limit applies to the whole process.
	const child = "FLAME_TEST_SHORT_USAGE_WRITE"
	if os.Getenv(child) == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), child+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("limited writer: %v\n%s", err, out)
		}
		return
	}

	workspace, err := directoryid.Bind(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewRepositoryStore(workspace)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1, 0)
	if err := store.RecordUse(t.Context(), "review", now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Library(), usageFile)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	signal.Ignore(syscall.SIGXFSZ)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1, Max: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordUse(t.Context(), "publish", now); !errors.Is(err, syscall.EFBIG) {
		t.Fatalf("record usage: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("committed usage changed: %q, %v", got, err)
	}
	if files, err := os.ReadDir(store.Library()); err != nil || len(files) != 1 {
		t.Fatalf("library after failed write: %v, %v", files, err)
	}
}
