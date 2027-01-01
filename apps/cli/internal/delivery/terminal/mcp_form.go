package terminal

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type mcpFormMode uint8

const (
	mcpFormCreate mcpFormMode = iota + 1
	mcpFormProbe
	mcpFormUpdate
)

func (m *mcpScreens) openMCPServerForm(mode mcpFormMode, server protocol.MCPServer) {
	presentation := m.session.context
	if !m.tasks.application(mcpOperation, m.service.Executables, func(programs []protocol.Executable, err error) {
		if err != nil {
			warnFailed(m, "list the programs that the host allows", err)
			return
		}
		if !m.session.context.current(presentation) {
			m.Warn(repeatInSession)
			return
		}
		flow := newMCPFormFlow(mode, server)
		flow.programs = programs
		flow.workspaceID = m.session.Workspace.ID
		m.showMCPFormStep(flow)
	}) {
		m.Warn(mcpOperation.busy().Error())
	}
}

func (m *mcpScreens) showMCPFormStep(flow *mcpFormFlow) {
	if flow.state != mcpFormEditing {
		return
	}
	if m.form != nil && m.form != flow {
		m.closeMCPForm(m.form)
	}
	m.form = flow
	if flow.dialog != nil {
		flow.dialog.Dismiss()
	}
	fields, secretFields, capture := m.mcpFormFields(flow)
	flow.secretFields = append(flow.secretFields, secretFields...)
	var dialog *control.Dialog
	// A step's callbacks act only while this step is the one presented.
	superseded := func() bool {
		return m.form != flow || flow.dialog != dialog || flow.state != mcpFormEditing
	}
	config := control.FormConfig{Title: flow.title(), Fields: fields, Verb: flow.submitLabel, Leave: "back"}
	config.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if superseded() {
			return scene.Unchanged, nil
		}
		capture()
		if flow.advance() {
			m.showMCPFormStep(flow)
			return scene.Unchanged, nil
		}
		m.submitMCPForm(flow)
		return scene.Applied, nil
	}
	config.CloseRequest = func() {
		if superseded() {
			return
		}
		capture()
		if flow.back() {
			m.showMCPFormStep(flow)
			return
		}
		m.closeMCPForm(flow)
	}
	step, total := flow.progress()
	config.Note = fmt.Sprintf("%d of %d", step, total)
	if step == 1 {
		config.Leave = "cancel"
	}
	dialog = m.stack.Form(config)
	flow.dialog = dialog
	dialog.Show()
}

func (m *mcpFormFlow) title() string {
	switch m.mode {
	case mcpFormProbe:
		return "Test MCP candidate"
	case mcpFormUpdate:
		return "Configure MCP server · " + m.server.Name
	default:
		return "Create MCP server"
	}
}

func (m *mcpFormFlow) submitLabel() string {
	if step, total := m.progress(); step < total {
		return "next"
	}
	switch m.mode {
	case mcpFormProbe:
		return "test"
	case mcpFormUpdate:
		return "save"
	default:
		return "create"
	}
}

func (m *mcpScreens) submitMCPForm(flow *mcpFormFlow) {
	submission, err := flow.prepare(m.service)
	if err != nil {
		flow.dialog.Warn(err.Error())
		return
	}
	if submission == nil {
		m.closeMCPForm(flow)
		m.Tell("nothing to change")
		return
	}
	if !m.tasks.admissionMutation(mcpOperation, submission.work, func(result mcpFormResult, err error) {
		m.settleMCPForm(flow, submission.text, result, err)
	}) {
		flow.dialog.Warn(mcpOperation.busy().Error())
		return
	}
	flow.state = mcpFormPending
	m.showMCPFormSubmission(flow)
	flow.dialog.Tell(submission.text.doing)
}

// settleMCPForm opens the form again when there is a reason to submit it again.
func (m *mcpScreens) settleMCPForm(flow *mcpFormFlow, text wording, result mcpFormResult, err error) {
	var to control.Notices = m
	unready := flow.mode == mcpFormProbe && result.status.State != protocol.MCPServerReady
	switch {
	case flow.state == mcpFormClosed:
	case err != nil || unready:
		flow.state = mcpFormEditing
		m.showMCPFormStep(flow)
		to = flow.dialog
	default:
		m.closeMCPForm(flow)
	}
	switch {
	case err != nil:
		warnFailed(to, text.do, err)
	case flow.mode == mcpFormProbe:
		tellServerTest(to, result.tested, result.status)
	default:
		to.Tell(text.done)
	}
}

func (m *mcpScreens) showMCPFormSubmission(flow *mcpFormFlow) {
	flow.dialog.Dismiss()
	flow.dialog = m.stack.Form(control.FormConfig{Title: "Submitting MCP form", CloseRequest: func() {
		if flow.state == mcpFormPending {
			m.closeMCPForm(flow)
		}
	}})
	flow.dialog.Show()
}

func (m *mcpScreens) closeMCPForm(flow *mcpFormFlow) {
	flow.close()
	if m.form == flow {
		m.form = nil
	}
}

func (m *mcpScreens) mcpFormFields(flow *mcpFormFlow) ([]*base.Field, []*base.Editor, func()) {
	set := &mcpFieldSet{theme: m.theme, clipboard: m.clipboard}
	switch flow.step {
	case mcpFormGeneral:
		set.generalFields(flow)
	case mcpFormHTTP:
		set.httpFields(flow)
	case mcpFormStdio:
		set.stdioFields(flow)
	case mcpFormPolicy:
		set.text("Handshake timeout (ms)", "Positive milliseconds", &flow.draft.timeoutMS, func(value string) error {
			_, err := parseMCPTimeout(value)
			return err
		})
	}
	return set.fields, set.secrets, set.collect
}

type mcpFieldSet struct {
	theme     kit.Theme
	clipboard base.Clipboard
	fields    []*base.Field
	secrets   []*base.Editor
	capture   []func()
}

func (s *mcpFieldSet) collect() {
	for _, capture := range s.capture {
		capture()
	}
}

func (s *mcpFieldSet) text(label, placeholder string, value *string, check func(string) error) {
	s.line(label, base.EditorConfig{Placeholder: placeholder}, value, check)
}

// secret asks for a value whose check depends on the answer to another field.
func secret[T comparable](s *mcpFieldSet, label, placeholder string, value *string, mode *base.Select[T], check func(string) error) {
	editor, field := s.line(label, base.EditorConfig{Placeholder: placeholder, Mask: "•"}, value, check)
	mode.Subscribe(field.InvalidateValidation)
	s.secrets = append(s.secrets, editor)
}

func (s *mcpFieldSet) line(label string, config base.EditorConfig, value *string, check func(string) error) (*base.Editor, *base.Field) {
	config.Initial, config.Clipboard = *value, s.clipboard
	editor, field := control.LineField(label, config, check)
	s.capture = append(s.capture, func() { *value = editor.Text() })
	s.fields = append(s.fields, field)
	return editor, field
}

func choiceField[T comparable](s *mcpFieldSet, label string, options []base.Option[T], value *T) *base.Select[T] {
	choice := base.NewSelect(base.SelectConfig[T]{Initial: *value, OptionsConfig: base.OptionsConfig[T]{Items: options, Row: control.DrawOption[T](s.theme)}})
	s.capture = append(s.capture, func() { *value = choice.Value() })
	s.fields = append(s.fields, base.NewField(base.FieldConfig{Label: label, Control: choice}))
	return choice
}

func (s *mcpFieldSet) generalFields(flow *mcpFormFlow) {
	draft := &flow.draft
	updating := flow.mode == mcpFormUpdate
	if !updating {
		s.text("Server name", "docs", &draft.name, control.Required)
	}
	choiceField(s, "Enabled", []base.Option[bool]{{Label: "Enabled", Value: true}, {Label: "Disabled", Value: false}}, &draft.enabled)
	s.text("Description", "Optional description", &draft.description, nil)
	transportLabel := "Transport"
	if updating {
		choiceField(s, "Connection change", []base.Option[bool]{{Label: "Keep current connection", Value: false}, {Label: "Replace connection", Value: true}}, &draft.replaceConnection)
		transportLabel = "Replacement transport"
	}
	choiceField(s, transportLabel, []base.Option[protocol.MCPTransport]{{Label: "Streamable HTTP", Value: protocol.MCPTransportHTTP}, {Label: "stdio process", Value: protocol.MCPTransportStdio}}, &draft.transport)
}

func (s *mcpFieldSet) httpFields(flow *mcpFormFlow) {
	draft := &flow.draft
	s.text("HTTP URL", "https://mcp.example/tools", &draft.url, control.Required)
	secretOptions := mcpSecretOptions(flow.mode)
	authorizationMode := choiceField(s, "Authorization change", secretOptions, &draft.authorizationMode)
	secret(s, "Authorization value", "Bearer …", &draft.authorization, authorizationMode, func(value string) error {
		if authorizationMode.Value().SetsValue() {
			return control.Required(value)
		}
		return nil
	})
	headersMode := choiceField(s, "Headers change", secretOptions, &draft.headersMode)
	secret(s, "Headers JSON", `{"X-Key":"secret"}`, &draft.headers, headersMode, func(value string) error {
		_, err := mcpSlots(headersMode.Value(), value, draft.currentHeaders, true)
		return err
	})
}

func (s *mcpFieldSet) stdioFields(flow *mcpFormFlow) {
	draft := &flow.draft
	programs := []base.Option[protocol.WriteRef]{{Label: "Select an allowed program"}}
	for _, program := range flow.programs {
		if !program.Enabled {
			continue
		}
		programs = append(programs, base.Option[protocol.WriteRef]{Label: fmt.Sprintf("%s · %.10s", program.Label, program.ID), Value: protocol.WriteRef{ID: program.ID, Version: program.Version}})
	}
	if len(programs) == 1 {
		programs[0].Label = "No programs allowed. Configure mcp.executables in the Runtime data directory."
	}
	if !slices.ContainsFunc(programs, func(p base.Option[protocol.WriteRef]) bool { return p.Value == draft.executable }) {
		draft.executable = protocol.WriteRef{}
	}
	program := choiceField(s, "Executable", programs, &draft.executable)
	secret(s, "Complete argv JSON", `["--stdio"]`, &draft.arguments, program, func(value string) error {
		if program.Value().ID == "" {
			return errors.New("select a program allowed by the host")
		}
		_, err := parseMCPArguments(value)
		return err
	})
	environmentMode := choiceField(s, "Environment change", mcpSecretOptions(flow.mode), &draft.environmentMode)
	secret(s, "Environment JSON", `{"TOKEN":"secret"}`, &draft.environment, environmentMode, func(value string) error {
		_, err := mcpSlots(environmentMode.Value(), value, draft.currentEnvironment, false)
		return err
	})
	directories := []base.Option[string]{{Label: "No workspace"}}
	if flow.workspaceID != "" {
		directories = append(directories, base.Option[string]{Label: "Current workspace", Value: flow.workspaceID})
	}
	if draft.workspaceID != "" && draft.workspaceID != flow.workspaceID {
		directories = append(directories, base.Option[string]{Label: "Configured workspace", Value: draft.workspaceID})
	}
	choiceField(s, "Working directory", directories, &draft.workspaceID)
}

func mcpSecretOptions(mode mcpFormMode) []base.Option[formChange] {
	if mode == mcpFormUpdate {
		return []base.Option[formChange]{
			{Label: "Keep current secret", Value: formChangeKeep},
			{Label: "Set replacement", Value: formChangeSet},
			{Label: "Clear secret", Value: formChangeClear},
		}
	}
	return []base.Option[formChange]{{Label: "No secret", Value: formChangeKeep}, {Label: "Set secret", Value: formChangeSet}}
}
