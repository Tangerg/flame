package runtime

import (
	"os"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func TestMain(tests *testing.M) { os.Exit(disttest.Run(tests, testsupport.PrepareFirstPartyPackages)) }
