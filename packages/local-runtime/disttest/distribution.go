package disttest

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

const DirectoryVariable = "FLAME_TEST_DISTRIBUTION"

var prepareOnly = flag.Bool("flame.prepare", false, "prepare companions beside this test executable and exit")

func Run(tests *testing.M, prepare func(context.Context, localruntime.Distribution) error) int {
	status, err := run(tests, prepare)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return status
}

func run(tests *testing.M, prepare func(context.Context, localruntime.Distribution) error) (_ int, err error) {
	flag.Parse()
	if flag.Lookup("test.list").Value.String() != "" {
		return tests.Run(), nil
	}
	current, executable, err := localruntime.CurrentDistribution()
	if err != nil {
		return 1, err
	}
	if *prepareOnly {
		return 0, prepare(context.Background(), current)
	}
	if path := os.Getenv(DirectoryVariable); path != "" {
		prepared, err := localruntime.DistributionAt(path)
		if err != nil {
			return 1, err
		}
		if prepared.Directory() == current.Directory() {
			return tests.Run(), nil
		}
	}

	// Production resolves companions beside its executable. A hard link in a
	// private sibling lets this run own every build and cleanup in that directory.
	directory, err := os.MkdirTemp(current.Directory(), ".flame-test-")
	if err != nil {
		return 1, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	deployment, err := localruntime.DistributionAt(directory)
	if err != nil {
		return 1, err
	}
	binary := filepath.Join(deployment.Directory(), filepath.Base(executable))
	if err := os.Link(executable, binary); err != nil {
		return 1, err
	}
	if err := prepare(context.Background(), deployment); err != nil {
		return 1, err
	}
	command := exec.Command(binary, os.Args[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	command.Env = append(os.Environ(), DirectoryVariable+"="+deployment.Directory())
	if err := command.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.Exited() {
			return exit.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
