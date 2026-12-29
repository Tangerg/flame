package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/segment"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type runFoundation struct {
	recovery    *persistence.RecoveryStore
	sessions    *sessions.Coordinator
	queries     *sessions.QueryCoordinator
	admissions  *ownership.Gate
	fileChanges func(workspace.FileChangeNotice)
}

func buildRunComposition(
	cfg assemblyConfig,
	lifetime *runtimeLifetime,
	policy policyComposition,
	workspaceServices workspaceComposition,
	composition executionComposition,
	foundation runFoundation,
) (runComposition, error) {
	var err error
	runEffectTasks := &taskgroup.Group{}
	lifetime.runEffectTasks = runEffectTasks
	runSegmentConfig := segment.Config{
		CheckRequests: func(ctx context.Context, sessionID identity.SessionID, rootID identity.RunID) error {
			history, err := cfg.stores.Sessions.HistoryID(ctx, sessionID)
			if err != nil {
				return err
			}
			set, err := foundation.queries.OpenRequests(ctx, sessionID, history, rootID)
			if err != nil {
				return err
			}
			return delivery.CheckAnswerBudget(ctx, cfg.stores.Idempotency.ActionKey(), policy.approvals, set)
		},
		Interrupts:          cfg.stores.Interrupts,
		Sessions:            cfg.stores.Sessions,
		Transcript:          cfg.stores.Transcript,
		ItemReplacer:        cfg.stores.Transcript,
		ToolInvocations:     cfg.stores.ToolInvocations,
		Conversation:        cfg.stores.Conversations,
		ContextState:        composition.transientSessions,
		State:               cfg.stores.Runs,
		ExecutorCheckpoints: cfg.stores.ExecutorCheckpoints,
		ExecutionTrees:      cfg.stores.ExecutorCheckpoints,
		ChildRunStarts:      cfg.stores.ChildRunStarts,
		Tx:                  segment.Transactor(cfg.stores.Transactor),
		PluginBindings: func(ctx context.Context, checkpointID string, checkpoint runs.ExecutorCheckpoint, apply func(context.Context) error) error {
			return cfg.stores.CommitPluginReferences(ctx, policy.framework.host, checkpointID, checkpoint, apply)
		},
	}
	runSegmentConfig.CommandAcceptances = cfg.stores.CommandAcceptances
	runSegmentConfig.ActorAuthority, err = plugins.NewRunActorAdmission(cfg.stores.Installations)
	if err != nil {
		return runComposition{}, err
	}
	runSegmentConfig.RememberedRules = cfg.stores.ApprovalRules
	runSegmentConfig.AcceptedContinuations = cfg.stores.AcceptedContinuations
	runSegmentEffects, err := segment.New(runSegmentConfig)
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct run-segment effects: %w", err)
	}
	runFinalizer, err := segment.NewFinalizer(segment.FinalizerConfig{
		Checkpoints:   workspaceServices.checkpoints,
		Notifications: composition.workingContexts,
		Tasks:         runEffectTasks,
	})
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct run finalizer: %w", err)
	}
	sessionNamer, err := segment.NewSessionNamer(segment.SessionNamerConfig{
		Titles:   foundation.sessions,
		Generate: composition.tools.pluginCalls.GenerateSessionTitle,
		Tasks:    runEffectTasks,
	})
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct session namer: %w", err)
	}
	runSegmentDependencies := runs.SegmentDependencies{
		Observations: composition.executor,
		Releases:     composition.executor,
		Publication: runs.PublicationPorts{
			Openings: runSegmentEffects, Events: runSegmentEffects, Barriers: runSegmentEffects, FileChanges: foundation.fileChanges,
		},
		ChildStarts:   runSegmentEffects,
		Namer:         sessionNamer,
		Finalizer:     runFinalizer,
		Runs:          cfg.stores.Runs,
		ToolAttempts:  cfg.stores.ToolInvocations,
		Admissions:    foundation.admissions,
		Now:           time.Now,
		NewRunID:      newRunID,
		NewSegmentID:  newSegmentID,
		Invalidations: policy.invalidations.publish,
	}
	runDependencies := runs.Dependencies{
		CommandAcceptances:    cfg.stores.CommandAcceptances,
		Continuation:          composition.executor,
		ApprovalRules:         policy.approvals,
		AcceptedContinuations: cfg.stores.AcceptedContinuations,
		Steering:              composition.executor,
		Sessions:              foundation.sessions,
		Interrupts:            cfg.stores.Interrupts,
		Checkpoints:           cfg.stores.ExecutorCheckpoints,
		Runs:                  cfg.stores.Runs,
		Items:                 cfg.stores.Transcript,
		Admissions:            foundation.admissions,
	}
	openingDependencies := runs.OpeningDependencies{
		CommandAcceptances: cfg.stores.CommandAcceptances,
		RootStarts:         composition.executor,
		Releases:           composition.executor,
		Conversation:       cfg.stores.Conversations,
		WorkingContexts:    composition.workingContexts,
		Models:             composition.models.coordinator,
		ModelSelector:      composition.tools.callComposition,
		Sessions:           foundation.sessions,
		SessionCreator:     foundation.sessions,
		RootRuns:           cfg.stores.Runs,
		Admissions:         foundation.admissions,
	}
	cancellationDependencies := runs.CancellationDependencies{
		RootCancellation:                   composition.executor,
		RunningSubtreeCanceler:             composition.executor,
		WaitingSubtreeCancellationPreparer: composition.executor,
		WaitingSubtreeCancellations:        runSegmentEffects,
		AcceptedSubtreeCancellations:       cfg.stores.AcceptedContinuations,
		SubtreeCancellationRestorer:        composition.executor,
		Terminations:                       foundation.recovery,
		Acceptances:                        cfg.stores.CommandAcceptances,
		Sessions:                           foundation.sessions,
		Interrupts:                         cfg.stores.Interrupts,
		Checkpoints:                        cfg.stores.ExecutorCheckpoints,
		Releases:                           composition.executor,
		Runs:                               cfg.stores.Runs,
		Items:                              cfg.stores.Transcript,
		Admissions:                         foundation.admissions,
	}
	openingDependencies.Isolation = composition.isolation
	return newRunComposition(runDependencies, openingDependencies, cancellationDependencies, runSegmentDependencies)
}

type runComposition struct {
	coordinator   *runs.Coordinator
	openings      *runs.Openings
	cancellations *runs.Cancellations
	segments      *runs.Segments
}

func newRunComposition(
	deps runs.Dependencies,
	openingDeps runs.OpeningDependencies,
	cancellationDeps runs.CancellationDependencies,
	segmentDeps runs.SegmentDependencies,
) (runComposition, error) {
	segments, err := runs.NewSegments(segmentDeps)
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct run segments: %w", err)
	}
	deps.Segments, openingDeps.Segments, cancellationDeps.Segments = segments, segments, segments
	coordinator, err := runs.NewCoordinator(deps)
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct run coordinator: %w", err)
	}
	openings, err := runs.NewOpenings(openingDeps)
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct run openings: %w", err)
	}
	cancellations, err := runs.NewCancellations(cancellationDeps)
	if err != nil {
		return runComposition{}, fmt.Errorf("runtime: construct run cancellations: %w", err)
	}
	return runComposition{coordinator: coordinator, openings: openings, cancellations: cancellations, segments: segments}, nil
}

type startupRunPhase uint8

const (
	startupRunPreparation startupRunPhase = iota
	startupRunRevival
	startupRunRecovered
)

func startupRunRecovery(stores *persistence.Bundle, sweepPluginContent func(context.Context) error, runCoordinator *runs.Coordinator, recoveryPersistence *persistence.RecoveryStore, executor *execution.InteractionExecutor, ownershipRecovery *ownership.RecoveryCoordinator) func(context.Context) error {
	var recoveryMu sync.Mutex
	phase := startupRunPreparation
	var uncertain runs.UncertainRevival
	return func(ctx context.Context) error {
		recoveryMu.Lock()
		defer recoveryMu.Unlock()
		if phase == startupRunRecovered {
			return nil
		}
		if err := stores.Frame().Admission().RecoveryError(); err != nil {
			return err
		}
		if phase == startupRunPreparation {
			if err := sweepPluginContent(ctx); err != nil {
				return fmt.Errorf("runtime: reclaim plugin content: %w", err)
			}
			phase = startupRunRevival
		}
		acceptedPending, err := runCoordinator.ReviveAcceptedContinuations(ctx)
		if err != nil {
			return fmt.Errorf("runtime: revive accepted continuations: %w", err)
		}
		err = uncertain.Reconcile(ctx, runCoordinator, recoveryPersistence, executor)
		uncertainPending := errors.Is(err, runs.ErrOriginalSourcePending)
		if err != nil && !uncertainPending {
			return fmt.Errorf("runtime: revive uncertain executions: %w", err)
		}
		if err := ownershipRecovery.Reconcile(ctx); err != nil {
			return fmt.Errorf("runtime: reconcile abandoned ownership: %w", err)
		}
		if acceptedPending || uncertainPending {
			return ownership.ErrRecoveryPending
		}
		phase = startupRunRecovered
		return nil
	}
}
