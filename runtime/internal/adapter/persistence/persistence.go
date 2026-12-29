package persistence

import (
	"context"
	"errors"
	"fmt"
	"os"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

type Bundle struct {
	db *database

	DataDirectory          string
	Transactor             Transactor
	ReadSnapshot           Transactor
	CommitPluginReferences PluginReferenceTransactor

	Sessions              *SessionStore
	Projects              *ProjectStore
	Runs                  *RunStore
	CommandAcceptances    *commandAcceptanceStore
	WorkspaceMutations    *WorkspaceMutationStore
	ResourceRetirements   *ResourceRetirementStore
	ExecutorCheckpoints   *ExecutorCheckpointStore
	Interrupts            *InterruptStore
	Transcript            *TranscriptStore
	Annotations           *annotationStore
	Providers             *ProviderStore
	MCPServers            *MCPServerStore
	Installations         *InstallationStore
	PluginReleases        *ReleaseStore
	PluginCommands        *pluginCommandStore
	ProviderSelections    *providerSelectionStore
	PluginCompositions    *compositionStore
	Conversations         *ConversationStore
	ModelCalls            *ModelCallStore
	ToolInvocations       *ToolInvocationStore
	ChildRunStarts        *ChildRunStartReservationStore
	Plan                  *PlanStore
	ApprovalModes         *ModeStore
	Goals                 *GoalStore
	ApprovalRules         *ApprovalRuleStore
	DisabledTools         *disabledToolStore
	UtilityRole           *RoleStore
	Trust                 *trustStore
	EmbeddingRole         *RoleStore
	ToolResults           *ToolResultStore
	Idempotency           *idempotencyStore
	AcceptedContinuations *acceptedContinuationStore
}

type Transactor func(context.Context, func(context.Context) error) error

type Config struct {
	ManagedSecrets    secret.Registry
	DataDirectory     string
	ValidateDirectory func() error
}

func Open(ctx context.Context, config Config) (*Bundle, error) {
	if config.ValidateDirectory == nil {
		return nil, errors.New("persistence: data directory ownership check is required")
	}
	if err := config.ValidateDirectory(); err != nil {
		return nil, err
	}
	dataDirectory, directoryErr := localruntime.DataDirectoryAt(config.DataDirectory)
	if directoryErr != nil {
		return nil, fmt.Errorf("persistence: data directory: %w", directoryErr)
	}
	config.DataDirectory = dataDirectory.Path()
	if mkdirErr := os.MkdirAll(config.DataDirectory, filesystem.PrivateDirectoryMode); mkdirErr != nil {
		return nil, fmt.Errorf("persistence: create data directory %q: %w", config.DataDirectory, mkdirErr)
	}
	if chmodErr := os.Chmod(config.DataDirectory, filesystem.PrivateDirectoryMode); chmodErr != nil {
		return nil, fmt.Errorf("persistence: protect data directory %q: %w", config.DataDirectory, chmodErr)
	}
	db, installations, err := openFrameworkDatabase(ctx, dataDirectory.DatabasePath(), config.ValidateDirectory)
	if err != nil {
		return nil, fmt.Errorf("could not open the Runtime database in %q: %w. If the schema differs, move this whole folder aside to start with fresh data", dataDirectory.Path(), err)
	}
	receipts, err := openIdempotencyStore(ctx, db)
	if err != nil {
		return nil, errors.Join(err, db.store.Close())
	}
	bundle := &Bundle{
		db:            db,
		DataDirectory: config.DataDirectory,
		Transactor: func(ctx context.Context, fn func(context.Context) error) error {
			if err := db.validateDirectory(); err != nil {
				return err
			}
			return db.write(ctx, fn)
		},
		ReadSnapshot:          db.read,
		Sessions:              newSessionStore(db),
		Projects:              &ProjectStore{db: db},
		Runs:                  newRunStore(db),
		CommandAcceptances:    newCommandAcceptanceStore(db),
		WorkspaceMutations:    &WorkspaceMutationStore{db: db, receipts: receipts},
		ResourceRetirements:   newResourceRetirementStore(db),
		ExecutorCheckpoints:   &ExecutorCheckpointStore{db: db},
		Interrupts:            newInterruptStore(db),
		Transcript:            newTranscriptStore(db),
		Annotations:           &annotationStore{db: db},
		Providers:             &ProviderStore{db: db, registry: config.ManagedSecrets},
		MCPServers:            &MCPServerStore{db: db, receipts: receipts, registry: config.ManagedSecrets},
		Installations:         installations,
		PluginCommands:        &pluginCommandStore{db: db},
		PluginReleases:        installations.releases,
		ProviderSelections:    newProviderSelectionStore(db),
		PluginCompositions:    newCompositionStore(db),
		Conversations:         newConversationStore(db),
		ModelCalls:            newModelCallStore(db),
		ToolInvocations:       newToolInvocationStore(db),
		ChildRunStarts:        newChildRunStartReservationStore(db),
		Plan:                  newPlanStore(db),
		ApprovalModes:         newModeStore(db),
		Goals:                 newGoalStore(db),
		ApprovalRules:         newApprovalRuleStore(db),
		DisabledTools:         &disabledToolStore{db: db},
		UtilityRole:           newRoleStore(db, "utility_role", "utility role"),
		Trust:                 newTrustStore(db),
		EmbeddingRole:         newRoleStore(db, "embedding_role", "embedding role"),
		ToolResults:           newToolResultStore(db),
		Idempotency:           receipts,
		AcceptedContinuations: newAcceptedContinuationStore(db),
	}
	bundle.CommitPluginReferences = bundle.commitPluginReferences
	return bundle, nil
}

func (b *Bundle) Frame() framesqlite.Store { return b.db.store }

func (b *Bundle) Close() error { return b.db.store.Close() }

func (b *Bundle) MCPAuthorization() *mcpAuthorizationStore {
	return newMCPAuthorizationStore(b.db)
}
