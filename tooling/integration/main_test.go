package integration

import (
	"os"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

func TestMain(tests *testing.M) { os.Exit(disttest.Run(tests, disttest.PrepareRuntime)) }
