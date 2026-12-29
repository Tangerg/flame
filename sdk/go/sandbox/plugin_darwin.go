//go:build darwin

package sandbox

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func IsolatedPluginArguments(executable, release, data string, arguments []string) ([]string, error) {
	if err := checkBackend(); err != nil {
		return nil, err
	}
	var profile strings.Builder
	profile.WriteString("(version 1)\n(deny default)\n(allow signal (target self))\n(allow sysctl-read (sysctl-name \"hw.ncpu\" \"hw.pagesize\" \"hw.pagesize_compat\"))\n")
	fmt.Fprintf(&profile, "(allow process-exec (literal %s))\n", strconv.Quote(executable))
	allowRestrictedReads(&profile, []string{release, data, "/usr/lib", "/System/Library"})
	fmt.Fprintf(&profile, "(allow file-write* (subpath %s))\n", strconv.Quote(data))
	return append([]string{"-p", profile.String(), "--", executable}, arguments...), nil
}

// Preserve the runner-owned PID while entering the system sandbox.
func EnterPluginIsolation(arguments []string) error {
	return syscall.Exec(sandboxExecPath, append([]string{sandboxExecPath}, arguments...), os.Environ())
}
