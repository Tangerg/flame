//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || windows

package filesystem_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
)

func TestDirectoryLeaseWaitReportsOriginalCancellation(t *testing.T) {
	directory := t.TempDir()
	owner, err := filesystem.TryDirectoryLease(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Release(); err != nil {
			t.Error(err)
		}
	})

	const waitBudget = 50 * time.Millisecond
	original := errors.New("operator stopped waiting for the directory")
	for _, test := range []struct {
		name  string
		cause error
	}{
		{name: "deadline", cause: context.DeadlineExceeded},
		{name: "retained cause", cause: original},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeoutCause(t.Context(), waitBudget, test.cause)
			defer cancel()
			borrowed, err := filesystem.AcquireDirectoryLease(ctx, directory)
			if borrowed != nil {
				t.Fatal(errors.Join(errors.New("the waiter acquired the directory held by its owner"), borrowed.Release()))
			}
			if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, test.cause) {
				t.Fatalf("directory wait lost its original cancellation: %v", err)
			}
			if strings.Count(err.Error(), context.DeadlineExceeded.Error()) != 1 ||
				strings.Count(err.Error(), test.cause.Error()) != 1 {
				t.Fatalf("directory wait repeated its cancellation: %v", err)
			}
		})
	}
}
