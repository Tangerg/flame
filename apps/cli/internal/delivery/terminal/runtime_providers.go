package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type modelConfigScreens struct {
	screenHost
	service        ModelConfiguration
	providerDialog *base.Dialog
}

func (m *modelConfigScreens) TestConfiguredProvider(providerID string) error {
	if err := flamemodel.ValidateProviderIdentity(providerID); err != nil {
		return fmt.Errorf("provider test: %w", err)
	}
	m.status.notify("testing provider " + providerID)
	started := m.tasks.admissionMutation(modelConfigOperation,
		func(ctx context.Context) (protocol.ProbeState, error) {
			return m.service.TestProvider(ctx, providerID)
		},
		func(outcome protocol.ProbeState, err error) {
			if err == nil {
				var message string
				message, err = providerProbeMessage(providerID, outcome)
				if err == nil {
					m.message(message)
					return
				}
			}
			m.message("provider test failed: " + err.Error())
		},
	)
	if !started {
		return modelConfigOperation.busy()
	}
	return nil
}

func (m *modelConfigScreens) ConfigureProvider(providerID string) error {
	if err := flamemodel.ValidateProviderIdentity(providerID); err != nil {
		return fmt.Errorf("provider configuration: %w", err)
	}
	presentation := m.session.context
	m.status.notify("loading provider " + providerID)
	started := m.tasks.application(modelConfigOperation,
		func(ctx context.Context) (protocol.Provider, error) {
			return m.service.Provider(ctx, providerID)
		},
		func(provider protocol.Provider, err error) {
			if err != nil {
				m.message("configure provider failed: " + err.Error())
				return
			}
			if !m.session.context.current(presentation) {
				m.message("provider loaded after the active session changed; reopen configuration to continue")
				return
			}
			m.openProviderConfig(provider)
		},
	)
	if !started {
		return modelConfigOperation.busy()
	}
	return nil
}

func (m *modelConfigScreens) openProviderConfig(provider protocol.Provider) {
	endpoint, key := m.providerEndpointFields(provider), m.providerKeyFields(provider)
	form := kit.FormConfig{
		Behavior: base.FormConfig{Fields: append(endpoint.fields, key.fields...)},
		Scope:    m.theme.Scope(),
		Hints:    []keymap.Action{base.Submit, base.Cancel},
	}
	var dialog *base.Dialog
	clearKey := func() { key.value.Session().Reset("") }
	dismiss := func() {
		clearKey()
		if m.providerDialog == dialog {
			dialog.Dismiss()
			m.providerDialog = nil
		}
	}
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if m.providerDialog != dialog {
			clearKey()
			return scene.Unchanged, nil
		}
		update, err := providerUpdate(provider, endpoint.change.Value(), endpoint.value.Text(), key.change.Value(), key.value.Text())
		if err != nil {
			return scene.Unchanged, fmt.Errorf("provider form: %w", err)
		}
		dismiss()
		if update.BaseURL.IsZero() && update.Credential == nil && update.Enabled == nil {
			m.message("provider configuration unchanged")
			return scene.Unchanged, nil
		}
		m.updateProvider(update)
		return scene.Applied, nil
	}

	title := "Configure provider · " + provider.ID
	if provider.Profile == nil {
		title += " · unavailable"
	}
	dressed := kit.NewForm(form)
	dialog = m.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   title,
			Content: dressed.Element(), CloseRequest: dismiss,
		},
		Scope: m.theme.Scope(),
		Where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		Fit:   true,
	})
	m.providerDialog = dialog
	dialog.Show()
}

// providerFields ask how a setting changes and for the value it may be set to.
type providerFields struct {
	change *base.Select[formChange]
	value  *base.Editor
	fields []*base.Field
}

func newProviderFields(label string, options []base.Option[formChange], initial formChange, valueLabel string, value base.EditorConfig, check func(string) error) providerFields {
	change := base.NewSelect(base.SelectConfig[formChange]{Initial: initial, OptionsConfig: base.OptionsConfig[formChange]{Items: options}})
	editor, field := lineField(valueLabel, value, func(value string) error {
		if !change.Value().SetsValue() {
			return nil
		}
		return check(value)
	})
	change.Subscribe(field.InvalidateValidation)
	return providerFields{change: change, value: editor, fields: []*base.Field{
		base.NewField(base.FieldConfig{Label: label, Control: change}), field,
	}}
}

func (m *modelConfigScreens) providerEndpointFields(provider protocol.Provider) providerFields {
	baseURL := ""
	if provider.BaseURL != nil {
		baseURL = *provider.BaseURL
	}
	baseMode := formChangeKeep
	if provider.Profile != nil && provider.Profile.Endpoint == protocol.EndpointRequired && provider.BaseURL == nil {
		baseMode = formChangeSet
	}
	options := []base.Option[formChange]{{Label: "Keep current endpoint", Value: formChangeKeep}}
	var policy flamemodel.EndpointPolicy
	if profile := provider.Profile; profile != nil && profile.Endpoint != protocol.EndpointFixed {
		options = append(options, base.Option[formChange]{Label: "Set endpoint", Value: formChangeSet})
		if profile.EndpointPolicy != nil {
			policy = *profile.EndpointPolicy
		}
	}
	if provider.BaseURL != nil {
		options = append(options, base.Option[formChange]{Label: "Clear endpoint", Value: formChangeClear})
	}
	value := base.EditorConfig{Placeholder: policy.Example, Initial: baseURL, Clipboard: m.clipboard}
	return newProviderFields("Endpoint change", options, baseMode, providerEndpointLabel(policy, baseURL), value, func(value string) error {
		if err := requiredText(value); err != nil {
			return err
		}
		return policy.ValidateOverride(strings.TrimSpace(value))
	})
}

func (m *modelConfigScreens) providerKeyFields(provider protocol.Provider) providerFields {
	keyOptions := []base.Option[formChange]{
		{Label: "Keep current key", Value: formChangeKeep},
	}
	if provider.Profile != nil {
		keyOptions = append(keyOptions, base.Option[formChange]{Label: "Set a stored key", Value: formChangeSet})
	}
	switch provider.CredentialSource {
	case protocol.ProviderKeySourceStored:
		keyOptions = append(keyOptions, base.Option[formChange]{Label: "Clear stored key", Value: formChangeClear})
	case protocol.ProviderKeySourceManaged:
		keyOptions = append(keyOptions, base.Option[formChange]{Label: "Unlink managed key", Value: formChangeClear})
	}
	value := base.EditorConfig{Mask: "•", Clipboard: m.clipboard}
	if provider.Credential.Configured {
		value.Placeholder = "configured · " + string(provider.CredentialSource)
	}
	return newProviderFields("API key change", keyOptions, formChangeKeep, "New API key", value, requiredText)
}

func providerEndpointLabel(policy flamemodel.EndpointPolicy, value string) string {
	label := "Endpoint URL"
	switch {
	case policy.AppendsPath != "":
		label += " (SDK appends " + policy.AppendsPath + ")"
		if effective := policy.EffectivePath(strings.TrimSpace(value)); effective != "" {
			label += format.Separator + effective
		}
	case policy.RequiredSuffix != "":
		label += " (must end with " + policy.RequiredSuffix + ")"
	case policy.Example != "":
		label += " (complete API base)"
	}
	return label
}

func providerUpdate(provider protocol.Provider, baseMode formChange, baseURL string, keyMode formChange, apiKey string) (protocol.UpdateProviderRequest, error) {
	update := protocol.UpdateProviderRequest{Provider: provider.ID, Version: provider.Version}
	if err := baseMode.Validate(); err != nil {
		return update, err
	}
	if err := keyMode.Validate(); err != nil {
		return update, err
	}
	switch baseMode {
	case formChangeSet:
		update.BaseURL = protocol.Set(strings.TrimSpace(baseURL))
	case formChangeClear:
		update.BaseURL = protocol.Clear[string]()
	case formChangeKeep:
	}
	switch keyMode {
	case formChangeSet:
		update.Credential = &protocol.SecretEdit{Op: protocol.SecretSet, Value: &apiKey}
	case formChangeClear:
		update.Credential = &protocol.SecretEdit{Op: protocol.SecretClear}
	case formChangeKeep:
	}
	return update, nil
}

func (m *modelConfigScreens) updateProvider(update protocol.UpdateProviderRequest) {
	m.status.notify("updating provider " + update.Provider)
	started := m.tasks.admissionMutation(modelConfigOperation,
		func(ctx context.Context) (protocol.Provider, error) {
			return m.service.UpdateProvider(ctx, update)
		},
		func(provider protocol.Provider, err error) {
			if err != nil {
				m.message("update provider failed: " + err.Error())
				return
			}
			m.message("provider updated · " + provider.ID)
		},
	)
	if !started {
		m.message(modelConfigOperation.busy().Error())
	}
}
