package bootstrap

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/agent/feedback"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
)

type readServices struct {
	workspaceFiles     *workspace.Files
	workspaceVCS       *workspace.VCS
	workspaceDiscovery *workspace.Discovery
	workspaceWatch     *workspace.Watch
	queries            *sessions.QueryCoordinator
	feedback           *feedback.Recorder
}

func buildReadServices(
	cfg assemblyConfig,
	lifetime *runtimeLifetime,
	workspaceServices workspaceComposition,
	execution executionComposition,
	sessionStores *persistence.SessionStores,
	admissions *ownership.Gate, publish invalidation.Publish,
) (readServices, error) {
	workspaceFiles, err := workspace.NewFiles(workspaceServices.scope, workspaceServices.files)
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: build workspace files: %w", err)
	}
	workspaceVCS, err := workspace.NewVCS(workspaceServices.scope, workspaceadapter.VCS{Git: workspaceServices.git})
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: build workspace vcs: %w", err)
	}
	workspaceDiscovery, err := workspace.NewDiscovery(workspaceServices.scope, cfg.stores.Sessions, workspaceadapter.Resolver{})
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: build workspace discovery: %w", err)
	}
	workspaceWatch, err := workspace.NewWatch(
		workspaceServices.scope,
		workspaceadapter.NewFileWatcher(lifetime.context, workspaceServices.git),
	)
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: build workspace git watch: %w", err)
	}
	queries, err := sessions.NewQueryCoordinator(sessions.QueryDependencies{
		Material:          sessionStores,
		WaitForSettlement: admissions.WaitForSettlement,
		ReadSnapshot:      cfg.stores.ReadSnapshot,
		ModelCalls:        cfg.stores.ModelCalls,
		Conversations:     cfg.stores.Conversations,
		Contexts:          execution.contexts,
		Transcript:        cfg.stores.Transcript,
		Interrupts:        cfg.stores.Interrupts,
		Runs:              cfg.stores.Runs,
		Sessions:          cfg.stores.Sessions,
	})
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: construct session queries: %w", err)
	}
	recorder, err := feedback.NewRecorder(execution.tools.pluginCalls, cfg.stores.Annotations, time.Now, publish)
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: construct feedback recorder: %w", err)
	}
	return readServices{
		workspaceFiles: workspaceFiles, workspaceVCS: workspaceVCS, workspaceDiscovery: workspaceDiscovery, workspaceWatch: workspaceWatch,
		queries: queries, feedback: recorder,
	}, nil
}
