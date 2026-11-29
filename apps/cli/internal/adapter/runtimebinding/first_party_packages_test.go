package runtimebinding

import (
	"os"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
)

func TestMain(tests *testing.M) {
	os.Exit(runtimefixture.RunWithRuntimeCompanions(tests))
}
