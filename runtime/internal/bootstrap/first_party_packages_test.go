package bootstrap

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

var firstPartyPackages string

func TestMain(tests *testing.M) {
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		panic(err)
	}
	firstPartyPackages = deployment.PluginDirectory()
	executable := filepath.Join(deployment.Directory(), fixturePluginName)
	// A crash helper re-executes this binary; only the process that built the
	// fixture may remove it while the parent's tests still use it.
	owner := testsupport.OwnsFirstPartyPackages(deployment)
	if owner {
		if err := preparePluginFixture(executable); err != nil {
			panic(err)
		}
	}
	status := testsupport.RunWithFirstPartyPackages(tests)
	if owner {
		if err := os.Remove(executable); err != nil {
			fmt.Fprintln(os.Stderr, err)
			status = 1
		}
	}
	os.Exit(status)
}
