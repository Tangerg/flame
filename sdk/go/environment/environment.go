// Package environment decides what a program that Flame starts learns from the
// environment that Flame was started with. Each result is safe for an
// [os/exec.Cmd], which hands on everything only when its environment is nil.
package environment

import (
	"runtime"
	"slices"
	"strings"
)

// The names are in upper case. Proxies are common in either case, and Windows
// ignores the case.
var (
	network = []string{"ALL_PROXY", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "SSL_CERT_DIR", "SSL_CERT_FILE"}
	account = []string{
		// Who the user is, and where their files and programs are.
		"HOME", "LOGNAME", "PATH", "SHELL", "TMPDIR", "USER",
		"APPDATA", "COMSPEC", "LOCALAPPDATA", "PATHEXT", "SYSTEMROOT", "TEMP", "TMP", "USERNAME", "USERPROFILE",
		// Their language and time.
		"LANG", "TZ",
		// Their keys, display and sound.
		"SSH_AUTH_SOCK",
		"DBUS_SESSION_BUS_ADDRESS", "DISPLAY", "PULSE_SERVER", "WAYLAND_DISPLAY", "XAUTHORITY",
	}
)

const (
	localePrefix  = "LC_"
	desktopPrefix = "XDG_"
	flamePrefix   = "FLAME_"
)

// Network returns the entries that tell how to reach the network.
func Network(entries []string) []string {
	return keep(entries, func(name string) bool { return slices.Contains(network, strings.ToUpper(name)) })
}

// Account returns the entries that describe the user's account and login
// session, with those of [Network]. A program of somebody else, such as a
// plugin, an MCP server or a language server, gets these and what it was
// configured with.
func Account(entries []string) []string {
	return keep(entries, func(name string) bool {
		name = strings.ToUpper(name)
		return slices.Contains(account, name) || slices.Contains(network, name) ||
			strings.HasPrefix(name, localePrefix) || strings.HasPrefix(name, desktopPrefix)
	})
}

// WithoutFlame returns the entries without Flame's own settings, which can hold
// a key. The user's own commands get these.
func WithoutFlame(entries []string) []string {
	return keep(entries, func(name string) bool { return !strings.HasPrefix(name, flamePrefix) })
}

// With returns the entries together with added ones. An added entry takes the
// place of one with the same name.
func With(entries []string, added ...string) []string {
	replaced := make(map[string]bool, len(added))
	for _, entry := range added {
		replaced[identity(nameOf(entry))] = true
	}
	kept := keep(entries, func(name string) bool { return !replaced[identity(name)] })
	return append(kept, added...)
}

func keep(entries []string, wanted func(name string) bool) []string {
	kept := make([]string, 0, len(entries))
	for _, entry := range entries {
		if wanted(nameOf(entry)) {
			kept = append(kept, entry)
		}
	}
	return kept
}

func nameOf(entry string) string {
	name, _, _ := strings.Cut(entry, "=")
	return name
}

func identity(name string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(name)
	}
	return name
}
