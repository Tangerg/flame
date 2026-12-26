package main

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/plugins/agentdocs/internal/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	documentsContribution = "documents"
	contextContribution   = "documents-context"
)

func newUnit(home string) (backend.Unit, error) {
	documents, documentsErr := contract.Capability()
	runContext, runContextErr := pluginsdk.RunContextContract()
	list, listErr := contract.ListMethod()
	contribute, contributeErr := pluginsdk.RunContextMethod()
	if err := errors.Join(documentsErr, runContextErr, listErr, contributeErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{documentsContribution: documents, contextContribution: runContext},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			listed, listErr := list.ImplementQuery(func(_ context.Context, request contract.ListRequest) (contract.Documents, error) {
				found, err := find(home, request.CWD)
				return found.describe(), refuse(err)
			})
			contributed, contributeErr := contribute.ImplementQuery(func(ctx context.Context, request pluginsdk.RunContextRequest) (pluginsdk.RunContext, error) {
				found, err := find(home, request.Execution.CWD)
				if err != nil {
					return pluginsdk.RunContext{}, refuse(err)
				}
				standing, err := found.instructions(ctx)
				return pluginsdk.RunContext{Standing: standing}, refuse(err)
			})
			if err := errors.Join(listErr, contributeErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{Contributions: map[string][]frame.Implementation{
				documentsContribution: {listed}, contextContribution: {contributed},
			}}, nil
		},
	}, nil
}

// refuse tells the user what is wrong with a document.
func refuse(err error) error {
	return pluginsdk.Refuse(err, func(error) (string, bool) { return pluginsdk.FailedCode, true })
}

func run(ctx context.Context, _ string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	unit, err := newUnit(home)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main(run) }
