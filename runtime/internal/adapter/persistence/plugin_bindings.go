package persistence

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type referenceWriteKey struct{}

type referenceWrite struct {
	checkpoint runs.ExecutorCheckpoint
}

type PluginReferenceTransactor func(ctx context.Context, host framehost.Host, identity string, checkpoint runs.ExecutorCheckpoint, fn func(context.Context) error) error

func (b *Bundle) commitPluginReferences(ctx context.Context, host framehost.Host, identity string, checkpoint runs.ExecutorCheckpoint, fn func(context.Context) error) error {
	if !host.Valid() || host.Admission() != b.Admission || identity == "" || fn == nil {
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
	}{"execution.checkpoint", identity, framevalue.Hash(encoded)})
	if err != nil {
		return err
	}
	return b.Admission.Admit(ctx, func(admitted context.Context) error {
		return b.commitPluginWrite(admitted, request, func(txCtx context.Context) error {
			previous, err := b.ExecutorCheckpoints.LoadCheckpoint(txCtx, checkpoint.RootMemberID)
			if err != nil && !errors.Is(err, runs.ErrExecutorCheckpointNotFound) {
				return err
			}
			if err := validateAddedReferences(txCtx, host, previous, checkpoint); err != nil {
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

func validateAddedReferences(ctx context.Context, host framehost.Host, previous, checkpoint runs.ExecutorCheckpoint) error {
	for _, activation := range checkpoint.Bindings {
		if slices.ContainsFunc(previous.Bindings, activation.Equal) {
			continue
		}
		if err := host.ValidateBindingUnder(ctx, activation.Binding()); err != nil {
			return err
		}
	}
	for _, resource := range checkpoint.Resources {
		if slices.Contains(previous.Resources, resource) {
			continue
		}
		if !plugins.ReleaseEnabled(host, resource) {
			return fmt.Errorf("%w: retained content source changed", framehost.ErrStaleBinding)
		}
	}
	return nil
}

func encodeCheckpointIdentity(checkpoint runs.ExecutorCheckpoint) ([]byte, error) {
	type contentSource struct {
		Installation string `json:"installation"`
		Release      string `json:"release"`
	}
	bindings := make([]string, len(checkpoint.Bindings))
	for index, activation := range checkpoint.Bindings {
		bindings[index] = activation.Identity().String()
	}
	resources := make([]contentSource, len(checkpoint.Resources))
	for index, dependency := range checkpoint.Resources {
		resources[index] = contentSource{dependency.InstallationID.String(), dependency.Digest.String()}
	}
	return json.Marshal(struct {
		Root      string          `json:"root"`
		Session   string          `json:"session"`
		Build     string          `json:"build"`
		Payload   []byte          `json:"payload"`
		Bindings  []string        `json:"bindings"`
		Resources []contentSource `json:"resources"`
	}{checkpoint.RootMemberID, checkpoint.SessionID.String(), checkpoint.BuildID, checkpoint.Payload, bindings, resources})
}

func (b *Bundle) commitPluginWrite(ctx context.Context, request []byte, fn func(context.Context) error) error {
	if err := b.Admission.CheckAdmitted(ctx); err != nil {
		return err
	}
	if err := b.ValidateDirectory(); err != nil {
		return err
	}
	id, err := b.PluginUses.PrepareUnder(ctx, request)
	if err != nil {
		return err
	}
	// A durable submission must settle under its original admission even if
	// the projector's caller stops waiting during shutdown.
	settling := context.WithoutCancel(ctx)
	settlement, err := b.PluginUses.CommitUnder(settling, id, request, func(admitted context.Context, executor sqlite.Executor) ([]byte, error) {
		if err := b.db.withExecutor(admitted, executor, fn); err != nil {
			return nil, err
		}
		return request, nil
	})
	if settlement.State == framehost.CommitIndeterminate || errors.Is(err, sqlite.ErrIndeterminate) {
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
	executions, err := s.frame.ExecutionDependencies(ctx)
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
	outstanding, err := s.frame.ExecutionDependencies(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(outstanding, func(ref frame.ReleaseRef) bool { return ref.InstallationID == id.Host() }), nil
}
