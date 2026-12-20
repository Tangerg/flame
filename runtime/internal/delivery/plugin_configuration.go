package delivery

import (
	"cmp"
	"context"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"

	skillspec "github.com/Tangerg/scope/skills"
)

func (s *Handler) commitPluginConfiguration(ctx context.Context, in protocol.ConfigurePluginRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return err
	}
	if len(in.Inputs)+len(in.Servers)+len(in.Skills) == 0 {
		return protocol.ErrConfigInvalid
	}
	changes := plugin.Configuration{Values: make(map[string]plugin.ValueChange, len(in.Inputs)), ServerEnablement: make(map[mcpserver.ServerName]bool, len(in.Servers)), SkillEnablement: in.Skills}
	var violations []protocol.FieldError
	invalid := func(field, key, detail string) {
		violations = append(violations, protocol.FieldError{Field: protocol.WirePointer(field).AppendToken(key), Detail: detail})
	}
	for key, edit := range in.Inputs {
		if !identity.ValidDeclarationID(key) {
			invalid("inputs", key, "must match "+identity.DeclarationIDPattern)
			continue
		}
		switch {
		case edit.Op == protocol.SecretSet && edit.Value != nil && edit.SecretID == "":
			changes.Values[key] = plugin.SetValue(*edit.Value)
		case edit.Op == protocol.SecretClear && edit.Value == nil && edit.SecretID == "":
			changes.Values[key] = plugin.ClearValue()
		default:
			return protocol.ErrSecretInvalid
		}
	}
	for raw, enabled := range in.Servers {
		name, err := mcpserver.ParseServerName(raw)
		if err != nil {
			invalid("servers", raw, err.Error())
			continue
		}
		changes.ServerEnablement[name] = enabled
	}
	for key := range in.Skills {
		if err := skillspec.ValidateName(key); err != nil {
			invalid("skills", key, err.Error())
		}
	}
	if len(violations) > 0 {
		slices.SortFunc(violations, func(a, b protocol.FieldError) int { return cmp.Compare(a.Field, b.Field) })
		return protocol.InvalidParameters(&protocol.ConstraintError{Fields: violations})
	}
	return o.installationError(s.plugins.Configure(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, changes, o.installation()))
}
