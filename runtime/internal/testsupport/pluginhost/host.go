package pluginhost

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
)

func New(t testing.TB, store *persistence.Bundle) *plugins.FrameworkDefinitions {
	t.Helper()
	if store == nil || !store.Frame.Valid() || !store.Admission.Valid() {
		t.Fatal("pluginhost: original framework store is required")
	}
	host, err := framehost.New(context.Background(), framehost.Config{
		Authority: store.Frame,
		Drivers:   []framehost.Driver{refusalDriver{frame.LocalProcess}, refusalDriver{frame.BrowserJS}, refusalDriver{frame.StaticResource}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if _, err := host.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	records, err := store.Frame.Installations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := plugins.NewFrameworkDefinitions(host, refuseSetup)
	if err != nil {
		t.Fatal(err)
	}
	if err := definitions.Restore(context.Background(), records, store.PluginReleases); err != nil {
		t.Fatal(err)
	}
	return definitions
}

type refusalDriver struct{ profile frame.Profile }

func (d refusalDriver) Profile() frame.Profile { return d.profile }
func (d refusalDriver) RealmBound() bool       { return d.profile == frame.BrowserJS }

func (refusalDriver) Prepare(ctx context.Context, setup framehost.Setup) ([]frame.ExportValue, error) {
	return refuseSetup(ctx, setup)
}

func refuseSetup(context.Context, frame.Setup) ([]frame.ExportValue, error) {
	return nil, errors.New("pluginhost: fixture does not execute plugins")
}
