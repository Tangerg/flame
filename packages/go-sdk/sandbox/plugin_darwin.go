//go:build darwin

package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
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
	// dyld opens the root directory during initialization.
	profile.WriteString("(allow file-read-data (literal \"/\"))\n")
	fmt.Fprintf(&profile, "(allow process-exec (literal %s))\n", strconv.Quote(executable))
	profile.WriteString("(allow file-read* (literal \"/dev/null\") (literal \"/dev/urandom\"))\n")
	parents := map[string]bool{}
	for _, directory := range []string{release, data, "/usr/lib", "/System/Library"} {
		fmt.Fprintf(&profile, "(allow file-read* (subpath %s))\n", strconv.Quote(directory))
		for parent := filepath.Dir(directory); !parents[parent]; parent = filepath.Dir(parent) {
			parents[parent] = true
			fmt.Fprintf(&profile, "(allow file-read-metadata (literal %s))\n", strconv.Quote(parent))
			if parent == "/" {
				break
			}
		}
	}
	fmt.Fprintf(&profile, "(allow file-write* (subpath %s))\n", strconv.Quote(data))
	return append([]string{"-p", profile.String(), "--", executable}, arguments...), nil
}

// Preserve the runner-owned PID while entering the system sandbox.
func EnterPluginIsolation(arguments []string) error {
	return syscall.Exec(sandboxExecPath, append([]string{sandboxExecPath}, arguments...), os.Environ())
}
