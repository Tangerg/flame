package runtimebinding

import (
	"os"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

func TestMain(tests *testing.M) {
	os.Exit(disttest.Run(tests, runtimefixture.BuildRuntimeCompanions))
}
