//go:build darwin

package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/sandbox"
)

func TestLaunchSandboxConfinesWrites(t *testing.T) {
	workspace := shellWorkspace(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")

	confiner, err := sandbox.NewConfiner(t.TempDir(), nil)
	shells, err := NewRegistry(Config{Program: "/bin/zsh", Confiner: confiner, Unconfinable: err, AlwaysJail: true})
	if err != nil {
		t.Fatalf("new shells: %v", err)
	}
	t.Cleanup(func() {
		if err := shells.Close(); err != nil {
			t.Error(err)
		}
	})

	run := func(command string) session.ShellOutput {
		sh, launchErr := shells.Launch(t.Context(), session.ShellOrigin{SessionID: "s1"}, workspace, command, 10*time.Second, false)
		if launchErr != nil {
			t.Fatalf("launch: %v", launchErr)
		}
		waitDone(t, sh)
		output, readErr := shells.Collect(sh)
		if readErr != nil || output.Shell.Exit == nil {
			t.Fatalf("read finished shell: %+v (%v)", output, readErr)
		}
		return output
	}

	git := exec.Command("git", "init", "--quiet")
	git.Dir = workspace.Path()
	git.Env = []string{"HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	if output, err := git.CombinedOutput(); err != nil {
		t.Fatalf("init repository: %v, %s", err, output)
	}
	if output := run("git status --porcelain"); output.Shell.Exit.Code != 0 || len(output.Bytes) != 0 {
		t.Fatalf("git status exited %d: %q", output.Shell.Exit.Code, output.Bytes)
	}
	if output := run("test -n \"$ZSH_VERSION\" && printf inside > inside.txt"); output.Shell.Exit.Code != 0 {
		t.Fatalf("inside write exited %d: %q", output.Shell.Exit.Code, output.Bytes)
	}
	content, err := os.ReadFile(filepath.Join(workspace.Path(), "inside.txt"))
	if err != nil || string(content) != "inside" {
		t.Fatalf("inside write = (%q, %v)", content, err)
	}

	if output := run("printf outside > " + strconv.Quote(outside)); output.Shell.Exit.Code == 0 {
		t.Fatal("write outside the workspace unexpectedly succeeded")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("outside write created a file: %v", err)
	}
}
