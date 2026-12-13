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

func main() {
	method, err := frame.NewTypedStreamingMethod[struct{}, string, bool](frame.MethodConfig{
		Name: "example.records/read.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read ordered test records.",
	})
	if err != nil {
		fail(err)
	}
	capability, err := contract.NewCapability(contract.CapabilityConfig{
		Reference:   "example.records/streaming.v1",
		Composition: contract.Selection,
		Scope:       extension.ScopeInstallation,
	}, method.Descriptor())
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
	backend.Main("stream query", func(ctx context.Context, _ string) error {
		return backend.Serve(ctx, backend.Unit{
			Name:          "contributor",
			Contributions: map[string]*contract.Capability{"contributor": capability},
			Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
				return backend.Prepared{Contributions: map[string][]frame.Implementation{"contributor": {read}}}, nil
			},
		})
	})
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
