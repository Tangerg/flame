package persistence

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type referenceWriteKey struct{}

type referenceWrite struct {
	checkpoint runs.ExecutorCheckpoint
}

type PluginReferenceTransactor func(ctx context.Context, host framehost.Host, checkpointID string, checkpoint runs.ExecutorCheckpoint, fn func(context.Context) error) error

func (b *Bundle) commitPluginReferences(ctx context.Context, host framehost.Host, checkpointID string, checkpoint runs.ExecutorCheckpoint, fn func(context.Context) error) error {
	if !host.Valid() || host.Admission() != b.db.store.Admission() || checkpointID == "" || fn == nil {
		return errors.New("persistence: original host, checkpoint identity and write-set are required")
	}
	if err := checkpoint.Validate(); err != nil {
		return err
	}
	checkpoint = checkpoint.Clone()
	encoded, err := encodeCheckpointIdentity(checkpoint)
	if err != nil {
		return err
	}
	request, err := json.Marshal(struct {
		Kind       string            `json:"kind"`
		Identity   string            `json:"identity"`
		Checkpoint framevalue.Digest `json:"checkpoint"`
	}{"execution.checkpoint", checkpointID, framevalue.Hash(encoded)})
	if err != nil {
		return err
	}
	return b.db.store.Admission().Admit(ctx, func(admitted context.Context) error {
		return b.commitPluginWrite(admitted, request, func(txCtx context.Context) error {
			previous, err := b.ExecutorCheckpoints.LoadCheckpoint(txCtx, checkpoint.RootMemberID)
			if err != nil && !errors.Is(err, runs.ErrExecutorCheckpointNotFound) {
				return err
			}
			added := slices.DeleteFunc(slices.Clone(checkpoint.Plugins), func(release plugin.Dependency) bool { return slices.Contains(previous.Plugins, release) })
			if err := plugins.RequireReleasesUnder(txCtx, host, added); err != nil {
				return err
			}
			return fn(context.WithValue(txCtx, referenceWriteKey{}, referenceWrite{checkpoint: checkpoint}))
		})
	})
}

func validateReferenceWrite(ctx context.Context, checkpoint runs.ExecutorCheckpoint) error {
	write, exists := ctx.Value(referenceWriteKey{}).(referenceWrite)
	if !exists || !write.checkpoint.Equal(checkpoint) {
		return errors.New("persistence: checkpoint differs from its original admitted write-set")
	}
	return nil
}

func encodeCheckpointIdentity(checkpoint runs.ExecutorCheckpoint) ([]byte, error) {
	type pluginRelease struct {
		Installation string `json:"installation"`
		Release      string `json:"release"`
	}
	releases := make([]pluginRelease, len(checkpoint.Plugins))
	for index, release := range checkpoint.Plugins {
		releases[index] = pluginRelease{release.InstallationID.String(), release.Digest.String()}
	}
	return json.Marshal(struct {
		Root    string          `json:"root"`
		Session string          `json:"session"`
		Build   string          `json:"build"`
		Payload []byte          `json:"payload"`
		Plugins []pluginRelease `json:"plugins"`
	}{checkpoint.RootMemberID, checkpoint.SessionID.String(), checkpoint.BuildID, checkpoint.Payload, releases})
}

func (b *Bundle) commitPluginWrite(ctx context.Context, request []byte, fn func(context.Context) error) error {
	if err := b.db.store.Admission().CheckAdmitted(ctx); err != nil {
		return err
	}
	if err := b.db.validateDirectory(); err != nil {
		return err
	}
	id, err := b.db.owner.PrepareUnder(ctx, request)
	if err != nil {
		return err
	}
	// A durable submission must settle under its original admission even if
	// the projector's caller stops waiting during shutdown.
	settling := context.WithoutCancel(ctx)
	settlement, err := b.db.owner.CommitUnder(settling, id, request, func(admitted context.Context, executor framesqlite.Executor) ([]byte, error) {
		if err := b.db.withExecutor(admitted, executor, fn); err != nil {
			return nil, err
		}
		return request, nil
	})
	if settlement.State == framehost.CommitIndeterminate || errors.Is(err, framesqlite.ErrIndeterminate) {
		return errors.Join(framehost.ErrRecoveryRequired, err)
	}
	return err
}

func (s *ReleaseStore) RetainsContent(ctx context.Context, digest framevalue.Digest) (bool, error) {
	return s.retained(ctx, digest, nil, true)
}

func (s *ReleaseStore) RetainsRelease(ctx context.Context, ref plugin.Dependency) (bool, error) {
	id := ref.InstallationID.Host()
	return s.retained(ctx, ref.Digest, &id, true)
}

// Content reclamation is digest-wide. Discovery additionally requires
// an association with this installation, even for byte-identical packages.
func (s *ReleaseStore) retained(ctx context.Context, digest framevalue.Digest, owner *frame.InstallationID, includeInstallation bool) (bool, error) {
	var retained bool
	err := s.db.read(ctx, func(tx context.Context) error {
		var installation any
		if owner != nil {
			installation = owner.String()
		}
		return s.db.connection(tx).QueryRowContext(tx, `SELECT EXISTS(
            SELECT 1 FROM plugin_installations WHERE ?3 AND (?1 IS NULL OR id=?1) AND (selected_digest=?2 OR staged_digest=?2)
            UNION ALL SELECT 1 FROM pending_plugin_release_references WHERE (?1 IS NULL OR installation_id=?1) AND digest=?2
        )`, installation, digest.String(), includeInstallation).Scan(&retained)
	})
	if err != nil || retained {
		return retained, err
	}
	executions, err := s.db.store.ExecutionDependencies(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(executions, func(dependency frame.ReleaseRef) bool {
		return (owner == nil || dependency.InstallationID == *owner) && dependency.Release == digest
	}), nil
}

func (s *ReleaseStore) InUse(ctx context.Context, ref plugin.Dependency) (bool, error) {
	id := ref.InstallationID.Host()
	return s.retained(ctx, ref.Digest, &id, false)
}

func (s *ReleaseStore) ProtectsInstallation(ctx context.Context, id identity.InstallationID) (bool, error) {
	outstanding, err := s.db.store.ExecutionDependencies(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(outstanding, func(ref frame.ReleaseRef) bool { return ref.InstallationID == id.Host() }), nil
}
