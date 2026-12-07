package bootstrap

import (
	"os"
	"os/exec"
	"regexp"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func lifecycleWaitBudget(t *testing.T) time.Duration {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		return time.Minute
	}
	return max(5*time.Second, time.Until(deadline)/4)
}

func runCrashHelper(t *testing.T, testName string, environment ...string) ([]byte, error) {
	t.Helper()
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+regexp.QuoteMeta(testName)+"$", "-test.timeout="+lifecycleWaitBudget(t).String())
	command.Env = testsupport.CrashHelperEnvironment(t, environment...)
	// A surviving backend can still hold the child's output pipe after its crash.
	command.WaitDelay = 3 * time.Second
	return command.CombinedOutput()
}
