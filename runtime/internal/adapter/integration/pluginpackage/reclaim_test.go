package pluginpackage

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/frame/runtime/distribution"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestInterruptedReleaseReclaimPreservesAnEarlierFailure(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	cause := errors.New("release reclaim interrupted")
	directory := disttest.TempDirectory(t)
	stores, err := persistencefixture.Open(t, t.Context(), filepath.Join(directory, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	lookups := 0
	content, err := distribution.Open(distribution.Config{
		Directory: filepath.Join(directory, "releases"),
		Admission: stores.Frame().Admission(),
		Trust:     func(context.Context, distribution.Source, distribution.Release) error { return nil },
		Retained: func(context.Context, framevalue.Digest) (bool, error) {
			lookups++
			switch lookups {
			case 1:
				return false, fs.ErrPermission
			case 2:
				cancel(cause)
			}
			return false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := content.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	releases, err := New(Config{
		Content: content, DataDirectory: stores.DataDirectory, Catalog: stores.PluginReleases, Deployment: testsupport.CurrentDistribution(t),
		HasQuery: delivery.Contract().HasUnaryQuery, Publish: func(invalidation.Notice) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"test.reclaim-one", "test.reclaim-two", "test.reclaim-three"}
	for _, name := range names {
		source := writePackage(t, map[string]string{
			"plugin.json": `{"$schema":"` + packagefile.ManifestSchema + `","name":"` + name + `"}`,
		})
		if _, err := materializePackage(t.Context(), releases, source); err != nil {
			t.Fatal(err)
		}
	}
	err = releases.Sweep(ctx)
	if !errors.Is(err, fs.ErrPermission) || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
		t.Fatalf("reclaim lost failure or cancellation: %v", err)
	}
	if strings.Count(err.Error(), cause.Error()) != 1 {
		t.Fatalf("reclaim reported the same interruption more than once: %v", err)
	}
	if err := releases.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if remaining, err := content.Digests(t.Context()); err != nil || len(remaining) != 0 {
		t.Fatalf("reclaim did not finish on the next sweep: %v, %v", remaining, err)
	}
}
