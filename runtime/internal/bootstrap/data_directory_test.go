package bootstrap

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestDataDirectoryLeaseProcess(t *testing.T) {
	path := os.Getenv("FLAME_TEST_DIRECTORY_LEASE")
	if path == "" {
		return
	}
	owner, err := openDataDirectory(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	fmt.Fprintln(os.Stdout, "owned")
	if _, err := bufio.NewReader(os.Stdin).ReadByte(); err != nil {
		t.Fatal(err)
	}
	os.Exit(78)
}

func TestDataDirectoryLeaseExcludesOtherProcessesUntilOwnerExit(t *testing.T) {
	path := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDataDirectoryLeaseProcess$")
	command.Env = append(os.Environ(), "FLAME_TEST_DIRECTORY_LEASE="+path)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = command.Wait() })
	if ready, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || ready != "owned\n" {
		t.Fatalf("directory owner readiness = %q, %v", ready, err)
	}
	for _, target := range []string{path, alias} {
		if unexpected, err := openDataDirectory(t.Context(), target); !errors.Is(err, errDataDirectoryInUse) {
			if unexpected != nil {
				_ = unexpected.Close()
			}
			t.Fatalf("another process acquired %q: %v", target, err)
		}
	}
	if _, err := stdin.Write([]byte{'x'}); err != nil {
		t.Fatal(err)
	}
	var exited *exec.ExitError
	if err := command.Wait(); !errors.As(err, &exited) || exited.ExitCode() != 78 {
		t.Fatalf("owner exit = %v", err)
	}
	successor, err := openDataDirectory(t.Context(), alias)
	if err != nil {
		t.Fatal(err)
	}
	if err := successor.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDataDirectoryCanonicalizesAndProtectsDirectory(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "data")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if err := os.Symlink(directory, alias); err != nil {
		t.Fatalf("create alias: %v", err)
	}
	setup, err := openDataDirectory(t.Context(), alias)
	if err != nil {
		t.Fatalf("acquire setup: %v", err)
	}
	defer func() { _ = setup.Close() }()
	physical, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatalf("resolve directory: %v", err)
	}
	if setup.directory != physical {
		t.Fatalf("canonical directory = %q, want %q", setup.directory, physical)
	}
	info, err := os.Stat(physical)
	if err != nil {
		t.Fatalf("stat directory: %v", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("directory permissions = %o, want 700", info.Mode().Perm())
	}
}

func TestDataDirectoryRejectsAReplacementWhileLeased(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "data")
	owner, err := openDataDirectory(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	}()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: owner.directory, ValidateDirectory: owner.validate})
	if err != nil {
		t.Fatal(err)
	}
	host := assembleTestRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("unused")))
	defer func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	}()
	bindTestEndpoint(t, host)
	endpoint := host.Endpoint()
	ctx := t.Context()
	if err := endpoint.CheckAdmission(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(directory, filepath.Join(root, "moved-data")); err != nil {
		t.Fatal(err)
	}
	if err := owner.validate(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing data directory = %v, want its filesystem cause", err)
	}
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := owner.validate(); err == nil {
		t.Fatal("replacement directory passed the original owner's validation")
	}
	if err := endpoint.CheckAdmission(ctx); !errors.Is(err, protocol.ErrUnavailable) {
		t.Fatalf("readiness after replacement: %v", err)
	}
	if result := endpoint.Invoke(ctx, delivery.RuntimeDescribe, struct{}{}, protocol.CommandOptions{}); !errors.Is(result.Failure, protocol.ErrUnavailable) {
		t.Fatalf("local discovery after replacement: %v", result.Failure)
	}
	if _, err := endpoint.ReadContent(ctx, "missing"); !errors.Is(err, protocol.ErrUnavailable) {
		t.Fatalf("content admission after replacement: %v", err)
	}
	if _, _, err := endpoint.StageContent(ctx, protocol.Upload{}, "", nil); !errors.Is(err, protocol.ErrUnavailable) {
		t.Fatalf("upload admission after replacement: %v", err)
	}
	if err := os.Remove(directory); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "moved-data"), directory); err != nil {
		t.Fatal(err)
	}
	if result := endpoint.Invoke(ctx, delivery.RuntimeDescribe, struct{}{}, protocol.CommandOptions{}); result.Failure != nil {
		t.Fatalf("local discovery after restoration: %v", result.Failure)
	}
}
