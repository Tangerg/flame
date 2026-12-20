package bootstrap

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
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
	usage              *sessions.UsageReporter
	feedback           *feedback.Recorder
}

func assembleReadServices(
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
	workspaceDiscovery, err := workspace.NewDiscovery(
		workspaceServices.scope, cfg.stores.Sessions, workspaceadapter.Resolver{}, promptsource.AgentDocs{},
	)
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
		Material: sessionStores, Annotations: cfg.stores.Annotations, ToolAttempts: cfg.stores.ToolInvocations,
		WaitForSettlement: admissions.WaitForSettlement,
		ReadSnapshot:      cfg.stores.ReadSnapshot,
		ModelInvocations:  cfg.stores.ModelInvocations,
		Transcript:        cfg.stores.Transcript,
		Interrupts:        cfg.stores.Interrupts,
		Runs:              cfg.stores.Runs,
		Sessions:          cfg.stores.Sessions,
		Plan:              cfg.stores.Plan,
	})
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: construct session queries: %w", err)
	}
	usage, err := sessions.NewUsageReporter(sessions.UsageDependencies{
		Source: cfg.stores.ModelInvocations, Now: time.Now,
	})
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: construct usage reporter: %w", err)
	}
	recorder, err := feedback.NewRecorder(execution.tools.pluginCalls, cfg.stores.Annotations, time.Now, publish)
	if err != nil {
		return readServices{}, fmt.Errorf("runtime: construct feedback recorder: %w", err)
	}
	return readServices{
		workspaceFiles: workspaceFiles, workspaceVCS: workspaceVCS, workspaceDiscovery: workspaceDiscovery, workspaceWatch: workspaceWatch,
		queries: queries, usage: usage, feedback: recorder,
	}, nil
}
