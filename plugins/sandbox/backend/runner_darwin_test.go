//go:build darwin

package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	scriptsandbox "github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
)

func TestNativeExecutionConfinesEffectsAndLeavesNothingBehind(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(secret, []byte("private-home-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLAME_SANDBOX_SECRET", "parent-credential")
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
	scripts := runner{scratch: filepath.Join(t.TempDir(), "scratch")}
	result, err := scripts.execute(t.Context(), wire.ExecuteInput{Script: "printf inside > private-file; test ! -r " + quote(secret) + " || exit 91; test ! -r " + quote(outside) + " || exit 93; if printf changed > " + quote(outside) + "; then exit 92; fi; printf '%s' \"${FLAME_SANDBOX_SECRET-unset}\"; exit 7", TimeoutMillis: 3000})
	if err != nil || result.Status != scriptsandbox.Completed || result.ExitCode != 7 || result.Stdout.Content != "unset" {
		t.Fatalf("native isolation lost its outcome: %+v %v", result, err)
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "original" {
		t.Fatalf("sandbox wrote outside its scratch root: %q %v", content, err)
	}
	binary, err := scripts.execute(t.Context(), wire.ExecuteInput{Script: "printf '\\377'", TimeoutMillis: 3000})
	raw, decodeErr := base64.StdEncoding.DecodeString(binary.Stdout.Content)
	if err != nil || decodeErr != nil || binary.Stdout.Encoding != scriptsandbox.Base64 || string(raw) != "\xff" {
		t.Fatalf("binary stdout was replaced: %+v %v %v", binary, err, decodeErr)
	}
	timed, err := scripts.execute(t.Context(), wire.ExecuteInput{Script: "sleep 10 & wait", TimeoutMillis: 100})
	if err != nil || timed.Status != scriptsandbox.TimedOut || timed.DurationMillis > 3000 {
		t.Fatalf("timeout did not terminate the command group: %+v %v", timed, err)
	}
	if entries, err := os.ReadDir(scripts.scratch); err != nil || len(entries) != 0 {
		t.Fatalf("an ended script left files behind: %v %v", entries, err)
	}
}
