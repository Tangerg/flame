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

	framehost "github.com/Tangerg/frame/host"
	"github.com/Tangerg/frame/sqlite"
	framevalue "github.com/Tangerg/frame/value"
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
		binding, err := plugins.DecodeActivation(activation)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(previous.Bindings, activation.Equal) {
			continue
		}
		if err := host.ValidateBindingUnder(ctx, binding); err != nil {
			return err
		}
	}
	for _, resource := range checkpoint.Resources {
		if slices.Contains(previous.Resources, resource) {
			continue
		}
		installation, exists := host.Installation(resource.InstallationID.Host())
		if !exists || !installation.Enabled || installation.Release != resource.Digest {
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
		bindings[index] = activation.Binding.String()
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
	}, nil)
	if settlement.State == framehost.CommitIndeterminate || !settlement.Synchronized {
		b.Admission.RequireRecovery(errors.Join(sqlite.ErrUnsettled, err))
		return errors.Join(framehost.ErrRecoveryRequired, err)
	}
	return errors.Join(err, b.PluginUses.CompactSettledUnder(settling))
}

func (b *Bundle) RecoverPluginBindings(ctx context.Context) error {
	if err := b.PluginUses.RecoverPrepared(ctx); err != nil {
		return err
	}
	pending, err := b.PluginUses.Pending(ctx)
	if err != nil {
		return err
	}
	for _, settlement := range pending {
		if settlement.State != framehost.Committed && settlement.State != framehost.NotCommitted {
			return sqlite.ErrUnsettled
		}
		if err := b.PluginUses.Confirm(ctx, settlement.ID); err != nil {
			return err
		}
	}
	return b.PluginUses.CompactSettled(ctx)
}

func (b *Bundle) PendingPluginBindings(ctx context.Context) ([]plugin.Activation, error) {
	bindings, _, err := pendingPluginReferences(ctx, b.db)
	if err != nil {
		return nil, err
	}
	var result []plugin.Activation
	for _, binding := range bindings {
		if !slices.ContainsFunc(result, binding.Equal) {
			result = append(result, binding)
		}
	}
	return result, nil
}

func (b *Bundle) RetainsPluginContent(ctx context.Context, digest framevalue.Digest) (bool, error) {
	retained, err := scopedValue(ctx, b.db.read, func(ctx context.Context) (bool, error) {
		installed, err := b.Installations.retainsRelease(ctx, digest)
		if err != nil || installed {
			return installed, err
		}
		dependencies, err := pendingPluginDependencies(ctx, b.db)
		return slices.ContainsFunc(dependencies, func(dependency plugin.Dependency) bool {
			return dependency.Digest == digest
		}), err
	})
	if err != nil || retained {
		return retained, err
	}
	executions, err := b.Frame.ExecutionDependencies(ctx)
	return slices.ContainsFunc(executions, func(dependency framehost.ReleaseRef) bool {
		return dependency.Release == digest
	}), err
}

func pendingPluginReferences(ctx context.Context, db *database) ([]plugin.Activation, []plugin.Dependency, error) {
	return scopedPair(ctx, db.read, func(ctx context.Context) ([]plugin.Activation, []plugin.Dependency, error) {
		commands, err := pendingCommandBindings(ctx, db)
		if err != nil {
			return nil, nil, err
		}
		checkpoints, resources, err := pendingCheckpointReferences(ctx, db)
		if err != nil {
			return nil, nil, err
		}
		return append(commands, checkpoints...), resources, nil
	})
}

func pendingPluginDependencies(ctx context.Context, db *database) ([]plugin.Dependency, error) {
	bindings, dependencies, err := pendingPluginReferences(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, activation := range bindings {
		dependencies = append(dependencies, activation.Dependencies...)
	}
	return plugin.CompactDependencies(dependencies), nil
}
