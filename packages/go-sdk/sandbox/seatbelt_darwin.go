//go:build darwin

package sandbox

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/capture"
	toolshell "github.com/Tangerg/scope/tools/shell"
)

const (
	sandboxExecPath         = "/usr/bin/sandbox-exec"
	systemShellSelector     = "/private/var/select/sh"
	sandboxProcessWaitDelay = time.Second
)

func checkBackend() error {
	if _, err := os.Stat(sandboxExecPath); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrUnavailable, sandboxExecPath, err)
	}
	return nil
}

func seatbeltCommand(root string, argv, readOnly, hidden []string) Command {
	return Command{
		Name: sandboxExecPath,
		Args: append([]string{"-p", seatbeltProfile(root, readOnly, hidden)}, argv...),
		Env:  scrubbedEnv(root),
	}
}

func seatbeltProfile(writableRoot string, readOnlyPaths, hiddenPaths []string) string {
	var profile strings.Builder
	profile.WriteString("(version 1)\n(deny default)\n")
	profile.WriteString("(allow process*)\n(allow signal (target self))\n")
	profile.WriteString("(allow sysctl-read)\n(allow mach-lookup)\n")
	profile.WriteString("(allow file-read*)\n")
	for _, value := range hiddenPaths {
		profile.WriteString("(deny file-read* (subpath ")
		profile.WriteString(strconv.Quote(value))
		profile.WriteString(") )\n")
	}
	for _, value := range readOnlyPaths {
		profile.WriteString("(allow file-read* (subpath ")
		profile.WriteString(strconv.Quote(value))
		profile.WriteString(") )\n")
	}
	profile.WriteString("(allow file-read* file-write* (subpath ")
	profile.WriteString(strconv.Quote(writableRoot))
	profile.WriteString(") )\n")
	return profile.String()
}

func restrictedCommand(root, script string, readOnly []string) Command {
	var profile strings.Builder
	profile.WriteString("(version 1)\n(deny default)\n(allow process-fork process-exec)\n(allow signal (target self))\n(allow sysctl-read)\n")
	profile.WriteString("(allow file-read-data (literal \"/\"))\n")
	profile.WriteString("(allow file-read* (literal \"/dev/null\") (literal \"/dev/urandom\"))\n")
	profile.WriteString("(allow file-write* (literal \"/dev/null\"))\n")
	// /bin/sh resolves the system selector before launching its interpreter.
	fmt.Fprintf(&profile, "(allow file-read-metadata (literal %s))\n", strconv.Quote(systemShellSelector))
	roots := []string{root, "/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/lib", "/usr/libexec", "/usr/share", "/System/Library"}
	roots = append(roots, readOnly...)
	ancestors := make(map[string]struct{})
	for _, path := range roots {
		fmt.Fprintf(&profile, "(allow file-read* (subpath %s))\n", strconv.Quote(path))
		for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
			if _, seen := ancestors[parent]; seen {
				break
			}
			ancestors[parent] = struct{}{}
			fmt.Fprintf(&profile, "(allow file-read-metadata (literal %s))\n", strconv.Quote(parent))
			if parent == "/" {
				break
			}
		}
	}
	fmt.Fprintf(&profile, "(allow file-write* (subpath %s))\n", strconv.Quote(root))
	return Command{
		Name: sandboxExecPath,
		Args: []string{"-p", profile.String(), "/bin/sh", "-ec", `ulimit -c 0; ulimit -f 131072; exec /bin/sh -c "$1"`, "flame-check", script},
		Env:  []string{"HOME=" + root, "TMPDIR=" + root, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C", "TZ=UTC"},
	}
}

func scrubbedEnv(root string) []string {
	return []string{
		"HOME=" + root,
		"TMPDIR=" + root,
		"PATH=" + cmp.Or(os.Getenv("PATH"), "/usr/bin:/bin"),
		"LANG=" + cmp.Or(os.Getenv("LANG"), "C.UTF-8"),
	}
}

type seatbeltRunner struct {
	readOnlyPaths []string
	hiddenPaths   []string
	restrictReads bool
}

func platformRunner(config Config) (commandRunner, error) {
	if err := checkBackend(); err != nil {
		return nil, err
	}
	paths, err := resolveReadOnlyPaths(config.ReadOnlyPaths)
	if err != nil {
		return nil, err
	}
	if config.RestrictReads {
		return seatbeltRunner{readOnlyPaths: paths, restrictReads: true}, nil
	}
	hidden, err := resolveHiddenHome(config.UserHome)
	if err != nil {
		return nil, err
	}
	return seatbeltRunner{readOnlyPaths: paths, hiddenPaths: []string{hidden}}, nil
}

func (s seatbeltRunner) Run(ctx context.Context, dir string, input toolshell.Input) (toolshell.Output, error) {
	if input.Cmd == "" {
		return toolshell.Output{}, errors.New("sandbox: command is required")
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return toolshell.Output{}, fmt.Errorf("sandbox: resolve workspace: %w", err)
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if input.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, input.Timeout)
		defer cancel()
	}
	var confined Command
	if s.restrictReads {
		confined = restrictedCommand(realDir, input.Cmd, s.readOnlyPaths)
	} else {
		confined = seatbeltCommand(realDir, []string{"/bin/sh", "-c", input.Cmd}, s.readOnlyPaths, s.hiddenPaths)
	}
	cmd := exec.CommandContext(runCtx, confined.Name, confined.Args...)
	cmd.Dir = realDir
	cmd.Env = confined.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Cancellation and normal teardown share one signal. After a successful kill,
	// Darwin may report EPERM while the group contains only exiting processes.
	stop := sync.OnceValue(func() error { return killProcessGroup(cmd) })
	cmd.Cancel = stop
	cmd.WaitDelay = sandboxProcessWaitDelay
	stdout, stderr := capture.NewWriter(MaxCommandOutputBytes), capture.NewWriter(MaxCommandOutputBytes)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	started := time.Now()
	err = cmd.Run()
	cleanupErr := stop()
	if errors.Is(cleanupErr, os.ErrProcessDone) {
		cleanupErr = nil
	}
	out := toolshell.Output{
		Stdout:               outputWithMarker(stdout),
		Stderr:               outputWithMarker(stderr),
		Duration:             time.Since(started),
		CancellationObserved: runCtx.Err() != nil,
	}
	var runErr error
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		out.ExitCode = exitErr.ExitCode()
	} else if err != nil {
		runErr = fmt.Errorf("sandbox: start command: %w", err)
	}
	return out, errors.Join(runErr, cleanupErr)
}

func killProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return os.ErrProcessDone
	}
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	if err == nil {
		return nil
	}
	return fmt.Errorf("sandbox: stop command descendants: %w", err)
}
