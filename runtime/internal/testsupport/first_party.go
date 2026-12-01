package testsupport

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

const (
	firstPartyDirectoryVariable = "FLAME_TEST_FIRST_PARTY_DIRECTORY"
	managedRuntimesDirectory    = "runtimes"
	nodeExecutable              = "node"
)

func OwnsFirstPartyPackages(deployment localruntime.Distribution) bool {
	return os.Getenv(firstPartyDirectoryVariable) != deployment.PluginDirectory()
}

func RunWithFirstPartyPackages(tests *testing.M) int {
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	directory := deployment.PluginDirectory()
	if !OwnsFirstPartyPackages(deployment) {
		return tests.Run()
	}
	if err := PrepareRuntimeCompanions(deployment); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		fmt.Fprintln(os.Stderr, "locate first-party test sources")
		return 1
	}
	script := filepath.Join(filepath.Dir(file), "../../..", "plugins", "scripts", "build-packages.mjs")
	command := exec.Command(nodeExecutable, script, "--os", goruntime.GOOS, "--arch", goruntime.GOARCH, "--output", directory)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	status := 1
	if err := command.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		if err := os.Setenv(firstPartyDirectoryVariable, directory); err != nil {
			fmt.Fprintln(os.Stderr, err)
		} else {
			status = tests.Run()
		}
	}
	if err := os.RemoveAll(directory); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.RemoveAll(filepath.Join(deployment.Directory(), managedRuntimesDirectory)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, path := range []string{deployment.RunnerExecutable(), filepath.Join(deployment.Directory(), "flame-worktree-writer"), deployment.PluginSandboxExecutable()} {
		if err := os.Remove(path); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return status
}

func PrepareRuntimeCompanions(deployment localruntime.Distribution) error {
	if err := prepareNativeCompanions(deployment.Directory()); err != nil {
		return err
	}
	return prepareNode(deployment.Directory())
}

func RunWithNode(tests *testing.M) int {
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := prepareNode(deployment.Directory()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	status := tests.Run()
	if err := os.RemoveAll(filepath.Join(deployment.Directory(), managedRuntimesDirectory)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return status
}

func prepareNode(directory string) error {
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		return fmt.Errorf("locate node companion test preparation")
	}
	script := filepath.Join(filepath.Dir(file), "../../..", "tooling", "node-companion.mjs")
	command := exec.Command(nodeExecutable, script, "--os", goruntime.GOOS, "--arch", goruntime.GOARCH, "--output", directory, "--offline")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func TempDirectory(t testing.TB) string {
	t.Helper()
	// Runtime companions use Unix sockets whose sockaddr capacity includes
	// the full data-directory path, including the fixture's parent name.
	directory, err := os.MkdirTemp("", "flame-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return os.Chmod(path, filesystem.PrivateDirectoryMode)
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	})
	return directory
}

func prepareNativeCompanions(directory string) error {
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		return fmt.Errorf("locate native companion sources")
	}
	command := exec.Command("go", "build", "-mod=readonly", "-o", directory,
		"github.com/Tangerg/frame/cmd/frame-runner", "./cmd/flame-worktree-writer", "./cmd/flame-plugin-sandbox")
	command.Dir = filepath.Join(filepath.Dir(file), "../..")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func CurrentDistribution(t testing.TB) localruntime.Distribution {
	t.Helper()
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	return deployment
}
