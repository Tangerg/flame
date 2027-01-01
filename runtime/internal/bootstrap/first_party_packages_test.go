package bootstrap

import (
	"context"
	"os"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

var firstPartyPackages string

func TestMain(tests *testing.M) {
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		panic(err)
	}
	firstPartyPackages = deployment.PluginDirectory()
	os.Exit(disttest.Run(tests, func(ctx context.Context, deployment localruntime.Distribution) error {
		if err := preparePluginFixtures(ctx, deployment.Directory()); err != nil {
			return err
		}
		return disttest.PrepareRuntime(ctx, deployment)
	}))
}
