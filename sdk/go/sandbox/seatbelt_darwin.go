//go:build darwin

package sandbox

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	sandboxExecPath     = "/usr/bin/sandbox-exec"
	systemShellSelector = "/private/var/select/sh"
)

func checkBackend() error {
	if _, err := os.Stat(sandboxExecPath); err != nil {
		return ErrUnavailable.Wrap(fmt.Errorf("%s: %w", sandboxExecPath, err))
	}
	return nil
}

func (c Confiner) command(root, executable string, args []string) (Command, error) {
	dir, err := os.MkdirTemp("", "flame-shell-")
	if err != nil {
		return Command{}, fmt.Errorf("sandbox: create command home: %w", err)
	}
	home, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Command{}, errors.Join(fmt.Errorf("sandbox: resolve command home: %w", err), os.RemoveAll(dir))
	}
	env := []string{"HOME=" + home, "TMPDIR=" + home}
	var profile strings.Builder
	profile.WriteString("(version 1)\n(deny default)\n(allow signal (target self))\n(allow sysctl-read)\n")
	if c.hiddenHome != "" {
		profile.WriteString("(allow process*)\n(allow mach-lookup)\n(allow file-read*)\n")
		fmt.Fprintf(&profile, "(deny file-read* (subpath %s))\n", strconv.Quote(c.hiddenHome))
		for _, path := range c.readOnlyPaths {
			fmt.Fprintf(&profile, "(allow file-read* (subpath %s))\n", strconv.Quote(path))
		}
		env = append(env, "PATH="+cmp.Or(os.Getenv("PATH"), "/usr/bin:/bin"), "LANG="+cmp.Or(os.Getenv("LANG"), "C.UTF-8"))
	} else {
		profile.WriteString("(allow process-fork process-exec)\n")
		// /bin/sh resolves the system selector before launching its interpreter.
		fmt.Fprintf(&profile, "(allow file-read-metadata (literal %s))\n", strconv.Quote(systemShellSelector))
		roots := []string{root, home, "/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/lib", "/usr/libexec", "/usr/share", "/System/Library"}
		allowRestrictedReads(&profile, append(roots, c.readOnlyPaths...))
		env = append(env, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C", "TZ=UTC")
		args = append([]string{"-ec", `ulimit -c 0; ulimit -f 131072; exec "$@"`, "flame-check", executable}, args...)
		executable = "/bin/sh"
	}
	profile.WriteString("(allow file-write* (literal \"/dev/null\"))\n")
	fmt.Fprintf(&profile, "(allow file-read* file-write* (subpath %s) (subpath %s))\n", strconv.Quote(root), strconv.Quote(home))
	return Command{
		Dir:  root,
		Name: sandboxExecPath,
		Args: append([]string{"-p", profile.String(), executable}, args...),
		Env:  env,
		home: home,
	}, nil
}

func allowRestrictedReads(profile *strings.Builder, roots []string) {
	// dyld opens the root directory during initialization.
	profile.WriteString("(allow file-read-data (literal \"/\"))\n")
	profile.WriteString("(allow file-read* (literal \"/dev/null\") (literal \"/dev/urandom\"))\n")
	parents := make(map[string]bool)
	for _, root := range roots {
		fmt.Fprintf(profile, "(allow file-read* (subpath %s))\n", strconv.Quote(root))
		for parent := filepath.Dir(root); !parents[parent]; parent = filepath.Dir(parent) {
			parents[parent] = true
			fmt.Fprintf(profile, "(allow file-read-metadata (literal %s))\n", strconv.Quote(parent))
		}
	}
}
