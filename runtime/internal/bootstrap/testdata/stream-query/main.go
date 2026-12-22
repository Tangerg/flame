package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/frame/sdk/go"
)

type rowQuery struct {
	Filter string `json:"filter/name~"`
	Cursor string `json:"/cursor,omitempty"`
}
type row struct {
	Key   string `json:"row/key"`
	Label string `json:"~label"`
}
type page struct {
	Rows []row  `json:"page/rows"`
	Next string `json:"~next,omitempty"`
}

func main() {
	method, err := frame.NewTypedStreamingMethod[struct{}, string, bool](frame.MethodConfig{
		Name: "example.records/read.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Observe complete snapshots of the test record.",
	})
	if err != nil {
		fail(err)
	}
	list, err := frame.NewTypedMethod[rowQuery, page](frame.MethodConfig{
		Name: "example.records/rows.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read a page with literal slash and tilde keys.",
	})
	if err != nil {
		fail(err)
	}
	capability, err := contract.NewCapability(contract.CapabilityConfig{
		Reference:       "example.records/streaming.v1",
		SnapshotStreams: []string{method.Method().Name()},
		Composition:     contract.Selection,
		Scope:           extension.ScopeInstallation,
	}, method.Method(), list.Method())
	if err != nil {
		fail(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "describe" {
		if _, err := fmt.Fprintln(os.Stdout, capability.Identity().String()); err != nil {
			fail(err)
		}
		return
	}
	read, err := method.ImplementQuery(func(ctx context.Context, _ struct{}, send frame.Send[string]) (bool, error) {
		for _, value := range []string{"first", "second"} {
			if err := send(ctx, value); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err != nil {
		fail(err)
	}
	rows, err := list.ImplementQuery(func(_ context.Context, in rowQuery) (page, error) {
		return page{Rows: []row{{Key: "first", Label: in.Filter}}}, nil
	})
	if err != nil {
		fail(err)
	}
	backend.Main("stream query", func(ctx context.Context, _ string) error {
		return backend.Serve(ctx, backend.Unit{
			Name:          "contributor",
			Contributions: map[string]*contract.Capability{"contributor": capability},
			Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
				return backend.Prepared{Contributions: map[string][]frame.Implementation{"contributor": {read, rows}}}, nil
			},
		})
	})
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
