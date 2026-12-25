package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type modelConfigScreens struct {
	screenHost
	service        ModelConfiguration
	providerDialog *dialogFrame
}

func (m *modelConfigScreens) TestConfiguredProvider(providerID string) error {
	if err := flamemodel.ValidateProviderIdentity(providerID); err != nil {
		return fmt.Errorf("provider test: %w", err)
	}
	started := m.tasks.announcing(m, "testing the provider "+providerID).admissionMutation(modelConfigOperation,
		func(ctx context.Context) (protocol.ProbeState, error) {
			return m.service.TestProvider(ctx, providerID)
		},
		func(outcome protocol.ProbeState, err error) {
			if err != nil {
				warnFailed(m, "test the provider "+providerID, err)
				return
			}
			tellProviderProbe(m, providerID, outcome)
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
	started := m.tasks.announcing(m, "loading the provider "+providerID).application(modelConfigOperation,
		func(ctx context.Context) (protocol.Provider, error) {
			return m.service.Provider(ctx, providerID)
		},
		func(provider protocol.Provider, err error) {
			if err != nil {
				warnFailed(m, "load the provider "+providerID, err)
				return
			}
			if !m.session.context.current(presentation) {
				m.warn(repeatInSession)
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
	var dialog *dialogFrame
	clearKey := func() { key.value.Session().Reset("") }
	dismiss := func() {
		clearKey()
		if m.providerDialog == dialog {
			dialog.Dismiss()
			m.providerDialog = nil
		}
	}
	title := "Configure provider · " + provider.ID
	if provider.Profile == nil {
		title += " · unavailable"
	}
	dialog = m.stack.form(formDialogConfig{
		title: title, submit: "save", leave: "cancel", closeRequest: dismiss,
		FormConfig: base.FormConfig{Fields: append(endpoint.fields, key.fields...), Gap: formGap, Submit: func(base.SubmissionID) (scene.ActionState, error) {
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
				m.tell("nothing to change")
				return scene.Unchanged, nil
			}
			m.updateProvider(update)
			return scene.Applied, nil
		}},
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

func (m *modelConfigScreens) newProviderFields(label string, options []base.Option[formChange], initial formChange, valueLabel string, value base.EditorConfig, check func(string) error) providerFields {
	change := base.NewSelect(base.SelectConfig[formChange]{Initial: initial, OptionsConfig: base.OptionsConfig[formChange]{Items: options, Row: drawOption[formChange](m.theme)}})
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
	return m.newProviderFields("Endpoint change", options, baseMode, providerEndpointLabel(policy, baseURL), value, func(value string) error {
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
	return m.newProviderFields("API key change", keyOptions, formChangeKeep, "New API key", value, requiredText)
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
	started := m.tasks.announcing(m, "saving the provider "+update.Provider).admissionMutation(modelConfigOperation,
		func(ctx context.Context) (protocol.Provider, error) {
			return m.service.UpdateProvider(ctx, update)
		},
		func(provider protocol.Provider, err error) {
			if err != nil {
				warnFailed(m, "save the provider "+update.Provider, err)
				return
			}
			m.tell("saved the provider " + provider.ID)
		},
	)
	if !started {
		m.warn(modelConfigOperation.busy().Error())
	}
}
