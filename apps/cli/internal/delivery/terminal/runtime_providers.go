package terminal

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

const (
	providersTitle       = "Model providers"
	providerDetailColumn = 24

	testProvider       keymap.Action = "test provider"
	disconnectProvider keymap.Action = "disconnect provider"
)

type modelConfigScreens struct {
	screenHost
	service ModelConfiguration
	catalog *models.Catalog
	// current is the provider of the current model, and missing the same one
	// while it is not connected.
	current, missing func() string
	// changed shows a new state of the catalog, and refresh reads it again.
	changed, refresh func()
	offerModels      func(reason string)

	page *control.PickerDialog[protocol.Provider]
	keys keymap.Map
	form *providerForm
}

func (m *modelConfigScreens) Tell(message string) { m.place().Tell(message) }

func (m *modelConfigScreens) Warn(message string) { m.place().Warn(message) }

func (m *modelConfigScreens) place() control.Notices {
	switch {
	case m.form != nil:
		return m.form.dialog
	case m.page.Dialog.Open():
		return m.page.Dialog
	default:
		return m.Notices
	}
}

func (m *modelConfigScreens) dismiss() {
	if m.form != nil {
		m.closeConnection(m.form)
	}
	m.page.Dialog.Dismiss()
}

func (m *modelConfigScreens) buildProviderPage() {
	m.keys.Bind(testProvider, input.Alt.Rune('t'))
	m.keys.Bind(disconnectProvider, input.Alt.Rune('d'))
	for _, binding := range m.keys.Bindings() {
		m.keys.SetPressOnly(binding.Action, true)
	}
	m.page = control.NewPickerDialog(control.PickerDialogConfig[protocol.Provider]{
		Stack: m.stack, Title: providersTitle, Verb: providerVerb, Stays: true,
		PickerConfig: control.PickerConfig[protocol.Provider]{
			Placeholder: "search providers", Column: providerDetailColumn,
			Key:    func(provider protocol.Provider) string { return provider.ID },
			Label:  func(provider protocol.Provider) string { return provider.ID },
			Detail: m.providerDetail,
			Indicator: func(provider protocol.Provider) text.Line {
				if provider.ID == m.missing() {
					return text.Of(m.theme.Glyphs.Free+" ", m.theme.Warning)
				}
				return chosenMark(m.theme, models.Connected(provider))
			},
			Empty: func() string {
				switch {
				case m.tasks.operations.Active(modelCatalogOperation):
					return "Loading providers" + m.theme.Glyphs.Ellipsis
				case len(m.catalog.Providers) == 0:
					return "No enabled plugin offers model providers"
				}
				return ""
			},
			Choose: m.openProvider,
		},
		Hints: m.providerHints, Keys: &m.keys, Do: m.actOnProvider,
	})
}

func providerVerb(provider protocol.Provider) string {
	switch {
	case provider.ID == "chatgpt" && (!provider.Configured || provider.Enabled):
		return "sign-in help"
	case !provider.Configured:
		return "connect"
	case !provider.Enabled:
		return "turn on"
	default:
		return "edit"
	}
}

func (m *modelConfigScreens) providerDetail(provider protocol.Provider) string {
	needed := ""
	if provider.ID == m.missing() {
		needed = "the current model needs it"
	}
	return control.JoinLabels(needed, providerState(provider))
}

func providerState(provider protocol.Provider) string {
	state, address := "", ""
	switch configured := provider.Configured; {
	case provider.Profile == nil:
		state = "no enabled plugin offers it"
	case configured && !provider.Enabled:
		state = "turned off"
	case !configured && provider.Credential.Configured:
		state = "no base URL yet"
	case !configured && provider.BaseURL != nil:
		state = "no API key yet"
	case provider.ConnectionSource == protocol.ProviderConnectionLaunch:
		state = "from Flame's configuration"
	case provider.ConnectionSource == protocol.ProviderConnectionManaged:
		state = "managed key"
	}
	if provider.BaseURL != nil {
		address = reading.OneLine(*provider.BaseURL)
	}
	return control.JoinLabels(state, address)
}

func (m *modelConfigScreens) providerHints() []control.Hint {
	provider, ok := m.page.Picker.Visible()
	if !ok {
		return nil
	}
	var hints []control.Hint
	if models.Connected(provider) {
		hints = append(hints, control.Hint{Key: control.FirstKey(&m.keys, testProvider), Label: "test", Action: testProvider})
	}
	if removal(provider) != "" {
		hints = append(hints, control.Hint{Key: control.FirstKey(&m.keys, disconnectProvider), Label: "remove", Action: disconnectProvider})
	}
	return hints
}

func (m *modelConfigScreens) actOnProvider(action keymap.Action) bool {
	provider, ok := m.page.Picker.List().PresentedCurrent()
	switch {
	case !ok:
	case action == testProvider && models.Connected(provider):
		m.testConnection(protocol.TestProviderRequest{Provider: provider.ID, Version: provider.Version},
			func(outcome protocol.ProbeState) { tellProviderProbe(m, provider.ID, outcome) })
	case action == disconnectProvider && removal(provider) != "":
		m.askDisconnect(provider)
	}
	return true
}

// ShowProviders starts at the provider of the current model.
func (m *modelConfigScreens) ShowProviders() {
	providers := m.listed()
	m.page.Show(providers)
	if index := slices.IndexFunc(providers, func(provider protocol.Provider) bool { return provider.ID == m.current() }); index >= 0 {
		m.page.Picker.List().Select(index)
	}
	m.refresh()
}

func (m *modelConfigScreens) presentProviders() {
	if m.page.Dialog.Open() {
		m.page.Picker.List().SetItems(m.listed())
	}
}

// listed begins with what the current model waits for and with what can be used.
func (m *modelConfigScreens) listed() []protocol.Provider {
	rank := func(provider protocol.Provider) int {
		switch {
		case provider.ID == m.missing():
			return 0
		case models.Connected(provider):
			return 1
		case provider.Configured:
			return 2
		case provider.Profile != nil:
			return 3
		default:
			return 4
		}
	}
	return slices.SortedStableFunc(slices.Values(m.catalog.Providers), func(x, y protocol.Provider) int { return cmp.Compare(rank(x), rank(y)) })
}

func (m *modelConfigScreens) openProvider(provider protocol.Provider) {
	switch {
	case provider.Profile == nil:
		m.Warn("no enabled plugin offers " + provider.ID)
	case provider.Configured && !provider.Enabled:
		needed := provider.ID == m.missing()
		m.change(protocol.UpdateProviderRequest{Provider: provider.ID, Version: provider.Version, Enabled: new(true)},
			wording{doing: "turning on " + provider.ID, do: "turn on " + provider.ID},
			func() { m.proceed(needed, provider.ID+" is turned on") })
	case provider.ID == "chatgpt":
		m.Tell("Manage ChatGPT sign-in in Settings → ChatGPT")
	default:
		m.openConnection(provider)
	}
}

func (m *modelConfigScreens) change(request protocol.UpdateProviderRequest, words wording, done func()) {
	started := m.tasks.announcing(m, words.doing).admissionMutation(modelConfigOperation,
		func(ctx context.Context) (protocol.Provider, error) { return m.service.UpdateProvider(ctx, request) },
		func(saved protocol.Provider, err error) {
			if err != nil {
				warnFailed(m, words.do, err)
				return
			}
			m.catalog.Adopt(saved)
			m.changed()
			m.refresh()
			done()
		},
	)
	if !started {
		m.Warn(modelConfigOperation.busy().Error())
	}
}

func (m *modelConfigScreens) testConnection(request protocol.TestProviderRequest, tested func(protocol.ProbeState)) {
	connection := "the connection to " + request.Provider
	m.tasks.announcing(m, "testing "+connection).application(providerTestOperation,
		func(ctx context.Context) (protocol.ProbeState, error) { return m.service.TestProvider(ctx, request) },
		func(outcome protocol.ProbeState, err error) {
			if err != nil {
				warnFailed(m, "test "+connection, err)
				return
			}
			tested(outcome)
		},
	)
}

// proceed goes back to the draft if the current model can answer now, or else
// on to the models that can.
func (m *modelConfigScreens) proceed(needed bool, done string) {
	switch {
	case needed:
		m.page.Dialog.Dismiss()
	case m.missing() != "":
		m.page.Dialog.Dismiss()
		m.offerModels(done + ", choose one of its models")
		return
	}
	m.Tell(done)
}

// removal says what goes with a saved connection. There is none to remove
// otherwise.
func removal(provider protocol.Provider) string {
	if provider.ID == "chatgpt" && provider.Profile != nil {
		return ""
	}
	switch provider.ConnectionSource {
	case protocol.ProviderConnectionSaved:
		if provider.Credential.Configured {
			return "Its saved API key and base URL are deleted. You need the key again to reconnect."
		}
		return "Its saved base URL is deleted."
	case protocol.ProviderConnectionManaged:
		return "Flame no longer uses the managed key here. The key itself is kept."
	case protocol.ProviderConnectionLaunch:
	}
	return ""
}

func (m *modelConfigScreens) askDisconnect(provider protocol.Provider) {
	request := protocol.UpdateProviderRequest{
		Provider: provider.ID, Version: provider.Version,
		BaseURL: protocol.Clear[string](), Credential: &protocol.SecretEdit{Op: protocol.SecretClear},
	}
	subject := "the connection to " + provider.ID
	m.confirm("Remove "+subject+"?", "Remove", removal(provider), func() {
		m.change(request, wording{doing: "removing " + subject, do: "remove " + subject}, func() { m.Tell("removed " + subject) })
	})
}

// providerForm asks for what connects a provider. The answers are tested before
// they are saved, so a key that is refused never replaces one that works.
type providerForm struct {
	id      string
	needed  bool
	catalog *models.Catalog
	key     *base.Editor
	address *base.Editor
	dialog  *control.Dialog
	// unproven is set while nothing answered at the address. The next submit
	// saves the answers all the same.
	unproven bool
}

// provider is the one that the catalog has by now. Others can change it too.
func (f *providerForm) provider() protocol.Provider {
	provider, _ := f.catalog.Provider(f.id)
	return provider
}

func (f *providerForm) policy() flamemodel.EndpointPolicy {
	if profile := f.provider().Profile; profile != nil && profile.EndpointPolicy != nil {
		return *profile.EndpointPolicy
	}
	return flamemodel.EndpointPolicy{}
}

func (f *providerForm) entered() (key, address string) {
	return strings.TrimSpace(f.key.Text()), strings.TrimSpace(f.address.Text())
}

func (f *providerForm) retargeted() bool {
	provider := f.provider()
	_, address := f.entered()
	saved := ""
	if provider.BaseURL != nil {
		saved = *provider.BaseURL
	}
	return address != saved
}

// problem is the first one from the top, with the editor that has to change.
func (f *providerForm) problem() (*base.Editor, error) {
	missingKey, wrongAddress := f.checkKey(), f.checkAddress()
	if wrongAddress != nil && (missingKey == nil || f.addressFirst()) {
		return f.address, wrongAddress
	}
	return f.key, missingKey
}

func (f *providerForm) addressFirst() bool {
	profile := f.provider().Profile
	return profile != nil && profile.Endpoint == protocol.EndpointRequired
}

func (f *providerForm) checkKey() error {
	key, _ := f.entered()
	provider := f.provider()
	switch required := provider.Profile != nil && provider.Profile.CredentialRequired; {
	case key != "":
	case !provider.Credential.Configured && required:
		return errors.New("enter an API key")
	// A key stays with the address that it was entered for.
	case provider.Credential.Configured && f.retargeted() && (required || provider.ConnectionSource != protocol.ProviderConnectionLaunch):
		return errors.New("the base URL is new, enter the API key again")
	}
	return nil
}

func (f *providerForm) checkAddress() error {
	_, address := f.entered()
	policy := f.policy()
	switch {
	case address == "":
		if f.addressFirst() {
			return errors.New("enter the base URL")
		}
	case policy.EffectivePath(address) == "":
		return errors.New("enter an address with http:// or https://, without a user name, query or fragment")
	case policy.ValidateOverride(address) != nil:
		return errors.New("the address has to end with " + policy.RequiredSuffix)
	}
	return nil
}

func (f *providerForm) request() (request protocol.UpdateProviderRequest, changes bool) {
	provider := f.provider()
	key, address := f.entered()
	request = protocol.UpdateProviderRequest{Provider: provider.ID, Version: provider.Version}
	if key != "" {
		request.Credential = &protocol.SecretEdit{Op: protocol.SecretSet, Value: &key}
	}
	if f.retargeted() {
		request.BaseURL = protocol.Clear[string]()
		if address != "" {
			request.BaseURL = protocol.Set(address)
		}
	}
	// To connect one that was turned off means to use it.
	if !provider.Enabled && !provider.Configured {
		request.Enabled = new(true)
	}
	return request, request.Credential != nil || !request.BaseURL.IsZero() || request.Enabled != nil
}

func (m *modelConfigScreens) openConnection(provider protocol.Provider) {
	f := &providerForm{id: provider.ID, needed: provider.ID == m.missing(), catalog: m.catalog}
	var keyField, addressField *base.Field
	keyLabel := "API key"
	if provider.ID == "opencode-go" {
		keyLabel += " · disable Use balance to prevent extra charges"
	}
	f.key, keyField = control.LineField(keyLabel, base.EditorConfig{Mask: "•", Placeholder: keyPlaceholder(provider), Clipboard: m.clipboard}, nil)
	address := ""
	if provider.BaseURL != nil {
		address = *provider.BaseURL
	}
	f.address, addressField = control.LineField(f.destination(address), base.EditorConfig{Initial: address, Placeholder: addressPlaceholder(provider), Clipboard: m.clipboard}, nil)
	// A test, and what it said, was about the earlier answers.
	edited := func(base.ChangeMap) {
		m.tasks.operations.Cancel(providerTestOperation)
		f.unproven = false
		f.dialog.Tell("")
		_, address := f.entered()
		addressField.SetLabel(f.destination(address))
	}
	f.key.Session().Subscribe(edited)
	f.address.Session().Subscribe(edited)
	fields := []*base.Field{keyField, addressField}
	switch provider.Profile.Endpoint {
	case protocol.EndpointFixed:
		fields = fields[:1]
	case protocol.EndpointRequired:
		slices.Reverse(fields)
	case protocol.EndpointConfigurable:
	}
	title, verb := "Connect "+provider.ID, "connect"
	if provider.Configured {
		title, verb = "Connection to "+provider.ID, "save"
	}
	if provider.Profile.InteractiveOnly {
		title += " · interactive only"
	}
	if policy := provider.Profile.EndpointPolicy; policy != nil && policy.FixedURL != "" {
		title += " · " + policy.FixedURL
	}
	change := func() string {
		if f.unproven {
			return "save anyway"
		}
		return verb
	}
	f.dialog = m.stack.Form(control.FormConfig{
		Title: title, Fields: fields, Verb: change, Leave: "back", CloseRequest: func() { m.closeConnection(f) },
		Submit: func(base.SubmissionID) (scene.ActionState, error) {
			m.connect(f)
			return scene.Applied, nil
		},
	})
	m.form = f
	f.dialog.Show()
}

// destination names where requests go once the provider has added its own path.
func (f *providerForm) destination(address string) string {
	const label = "Base URL"
	appended := f.policy().AppendsPath
	if appended == "" || f.policy().EffectivePath(address) == "" {
		return label
	}
	return label + ", requests go to " + strings.TrimRight(address, "/") + appended
}

func keyPlaceholder(provider protocol.Provider) string {
	switch {
	case !provider.Credential.Configured:
		return "paste your key"
	case provider.ConnectionSource == protocol.ProviderConnectionLaunch:
		return "from Flame's configuration, a key entered here is used instead"
	case provider.ConnectionSource == protocol.ProviderConnectionManaged:
		return "managed, leave empty to keep it"
	default:
		return "saved, leave empty to keep it"
	}
}

func addressPlaceholder(provider protocol.Provider) string {
	example := ""
	if policy := provider.Profile.EndpointPolicy; policy != nil {
		example = policy.Example
	}
	if provider.Profile.Endpoint == protocol.EndpointRequired {
		return example
	}
	return "only for a gateway or proxy"
}

func (m *modelConfigScreens) closeConnection(f *providerForm) {
	if m.form != f {
		return
	}
	m.tasks.operations.Cancel(providerTestOperation)
	f.key.Session().Reset("")
	m.form = nil
	f.dialog.Dismiss()
}

func (m *modelConfigScreens) connect(f *providerForm) {
	if m.form != f {
		return
	}
	m.tasks.operations.Cancel(providerTestOperation)
	if editor, err := f.problem(); err != nil {
		m.Warn(err.Error())
		_ = editor.Element().RequestFocusFirst()
		return
	}
	request, changes := f.request()
	finish := func(done string) {
		m.closeConnection(f)
		m.proceed(f.needed, done)
	}
	save := func(done string) {
		m.change(request, wording{doing: "saving the connection", do: "save the connection"}, func() { finish(done) })
	}
	if f.unproven {
		save("saved the connection to " + f.id)
		return
	}
	test := protocol.TestProviderRequest{Provider: f.id, Version: request.Version, BaseURL: request.BaseURL, Credential: request.Credential}
	m.testConnection(test, func(outcome protocol.ProbeState) {
		switch connected := f.id + " is connected"; {
		case outcome == protocol.ProbeReachable && changes:
			save(connected)
			return
		case outcome == protocol.ProbeReachable:
			finish(connected)
			return
		case outcome == protocol.ProbeInvalidCredentials:
			f.key.SelectAll()
			_ = f.key.Element().RequestFocusFirst()
		default:
			f.unproven = changes
		}
		tellProviderProbe(m, f.id, outcome)
	})
}
