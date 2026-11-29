package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/cmd"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

const (
	failureExitStatus = 1
	signalExitBase    = 128
)

func main() {
	os.Exit(run())
}

func run() int {
	flameHome, err := localruntime.ProductRoot()
	if err != nil {
		return reportFailure(err, failureExitStatus)
	}
	owner, err := newRuntimeOwnerAt(flameHome)
	if err != nil {
		return reportFailure(err, failureExitStatus)
	}
	return runWithDependencies(runtimeDependencies(owner, filepath.Join(flameHome, "cli")), owner)
}

func runWithDependencies(dependencies cmd.Dependencies, owner runtimeOwner) int {
	ctx, stop := processSignalContext()
	defer stop()

	root, err := cmd.NewRoot(dependencies, acp.NewStdioTransport())
	if err == nil {
		root.SetIn(os.Stdin)
		root.SetOut(os.Stdout)
		root.SetErr(os.Stderr)
		err = root.ExecuteContext(ctx)
	}
	err = errors.Join(err, shutdownRuntimeOwner(context.WithoutCancel(ctx), owner))
	status := failureExitStatus
	if received, ok := context.Cause(ctx).(processSignal); ok {
		status = signalExitBase + int(received)
		if !errors.Is(err, received) {
			err = errors.Join(received, err)
		}
	}
	if err == nil {
		return 0
	}
	return reportFailure(err, status)
}

func reportFailure(err error, status int) int {
	_, _ = fmt.Fprintln(os.Stderr, "Error:", err)
	return status
}

type runtimeOwner interface {
	Shutdown(context.Context) error
}

func shutdownRuntimeOwner(ctx context.Context, owner runtimeOwner) error {
	if err := owner.Shutdown(ctx); err != nil {
		return fmt.Errorf("close runtime: %w", err)
	}
	return nil
}

type processSignal syscall.Signal

func (s processSignal) Error() string {
	switch syscall.Signal(s) {
	case syscall.SIGINT:
		return "received SIGINT"
	case syscall.SIGTERM:
		return "received SIGTERM"
	default:
		return fmt.Sprintf("received signal %d", s)
	}
}

func (processSignal) Unwrap() error { return context.Canceled }

func processSignalContext() (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(context.Background())
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case received := <-signals:
			// Restore the default handler after the first request so a second signal
			// can still terminate a process whose graceful shutdown is stuck.
			signal.Stop(signals)
			cancel(processSignal(received.(syscall.Signal)))
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		signal.Stop(signals)
		cancel(nil)
		<-done
	}
}
