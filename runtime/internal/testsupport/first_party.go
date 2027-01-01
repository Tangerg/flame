package testsupport

import (
	"os"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

func CrashHelperEnvironment(t testing.TB, entries ...string) []string {
	t.Helper()
	// A crashed helper cannot clean up. testing.T.TempDir prefers GOTMPDIR
	// over the system temp directory, so the parent must own both.
	dir := disttest.TempDirectory(t)
	env := append(os.Environ(), entries...)
	return append(env, "TMPDIR="+dir, "GOTMPDIR="+dir)
}

func CurrentDistribution(t testing.TB) localruntime.Distribution {
	t.Helper()
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	return deployment
}
