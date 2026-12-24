package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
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
			m.message("Load host executables failed · " + err.Error())
			return
		}
		if !m.session.context.current(presentation) {
			m.message("The active session changed. Open the form again.")
			return
		}
		flow := newMCPFormFlow(mode, server)
		flow.programs = programs
		flow.workspaceID = m.session.current.Workspace.ID
		m.showMCPFormStep(flow)
	}) {
		m.message(mcpOperation.busy().Error())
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
	var dialog *dialogFrame
	// A step's callbacks act only while this step is the one presented.
	superseded := func() bool {
		return m.form != flow || flow.dialog != dialog || flow.state != mcpFormEditing
	}
	config := formDialogConfig{title: flow.title(), submit: flow.submitLabel(), leave: "back"}
	config.FormConfig = base.FormConfig{Fields: fields, Gap: formGap, Submit: func(base.SubmissionID) (scene.ActionState, error) {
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
	}}
	config.closeRequest = func() {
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
	config.note = fmt.Sprintf("%d of %d", step, total)
	if step == 1 {
		config.leave = "cancel"
	}
	dialog = m.stack.form(config)
	flow.dialog = dialog
	dialog.Show()
}

func (f *mcpFormFlow) title() string {
	switch f.mode {
	case mcpFormProbe:
		return "Test MCP candidate"
	case mcpFormUpdate:
		return "Configure MCP server · " + mcp.ServerLabel(f.server)
	default:
		return "Create MCP server"
	}
}

func (f *mcpFormFlow) submitLabel() string {
	if step, total := f.progress(); step < total {
		return "next"
	}
	switch f.mode {
	case mcpFormProbe:
		return "test"
	case mcpFormUpdate:
		return "save"
	default:
		return "create"
	}
}

func (m *mcpScreens) submitMCPForm(flow *mcpFormFlow) {
	if m.form != flow || (flow.state != mcpFormEditing && flow.state != mcpFormUncertain) {
		return
	}
	submission, err := flow.prepare(m.service, m.replayPolicy)
	if err != nil {
		flow.dialog.warn(err.Error())
		return
	}
	if submission == nil {
		m.closeMCPForm(flow)
		m.message("MCP server configuration unchanged")
		return
	}
	apply := func(result mcpFormResult, err error) {
		if flow.state == mcpFormClosed {
			return
		}
		flow.settle(err)
		if err != nil {
			message := submission.label + " failed: " + err.Error()
			if flow.state == mcpFormEditing {
				m.showMCPFormStep(flow)
				flow.dialog.warn(message)
			} else {
				message = submission.label + " outcome unknown: " + err.Error()
				m.showMCPFormSubmission(flow, message)
			}
			m.message(message)
			return
		}
		m.closeMCPForm(flow)
		if flow.mode == mcpFormProbe {
			message, err := mcpProbeMessage(result.probeName, result.probe)
			if err != nil {
				m.message(submission.label + " returned an invalid result: " + err.Error())
				return
			}
			m.message(message)
			return
		}
		m.message(submission.label + " complete")
	}
	retained := flow.state == mcpFormUncertain
	started := m.tasks.admissionMutation(mcpOperation, func(ctx context.Context) (mcpFormResult, error) { return submission.work(ctx, retained) }, apply)
	if !started {
		flow.dialog.warn(mcpOperation.busy().Error())
		m.message(mcpOperation.busy().Error())
		return
	}
	flow.admitted(submission)
	m.status.notify(submission.label)
	m.showMCPFormSubmission(flow, submission.label)
}

func (m *mcpScreens) showMCPFormSubmission(flow *mcpFormFlow, message string) {
	flow.dialog.Dismiss()
	var dialog *dialogFrame
	current := func() bool { return m.form == flow && flow.dialog == dialog }
	config := formDialogConfig{title: "Submitting MCP form", closeRequest: func() {
		if current() {
			m.closeMCPForm(flow)
		}
	}}
	switch flow.state {
	case mcpFormUncertain:
		config.title, config.submit = "MCP outcome unknown", "retry the original request"
	case mcpFormBlocked:
		config.title = "MCP outcome unknown · replay is unavailable"
	case mcpFormEditing, mcpFormPending, mcpFormClosed:
	}
	config.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if current() {
			m.submitMCPForm(flow)
		}
		return scene.Applied, nil
	}
	dialog = m.stack.form(config)
	dialog.tell(message)
	flow.dialog = dialog
	dialog.Show()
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
	editor, field := lineField(label, config, check)
	s.capture = append(s.capture, func() { *value = editor.Text() })
	s.fields = append(s.fields, field)
	return editor, field
}

func choiceField[T comparable](s *mcpFieldSet, label string, options []base.Option[T], value *T) *base.Select[T] {
	choice := base.NewSelect(base.SelectConfig[T]{Initial: *value, OptionsConfig: base.OptionsConfig[T]{Items: options, Row: drawOption[T](s.theme)}})
	s.capture = append(s.capture, func() { *value = choice.Value() })
	s.fields = append(s.fields, base.NewField(base.FieldConfig{Label: label, Control: choice}))
	return choice
}

func (s *mcpFieldSet) generalFields(flow *mcpFormFlow) {
	draft := &flow.draft
	updating := flow.mode == mcpFormUpdate
	if !updating {
		s.text("Server name", "docs", &draft.name, requiredText)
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
	s.text("HTTP URL", "https://mcp.example/tools", &draft.url, requiredText)
	secretOptions := mcpSecretOptions(flow.mode)
	authorizationMode := choiceField(s, "Authorization change", secretOptions, &draft.authorizationMode)
	secret(s, "Authorization value", "Bearer …", &draft.authorization, authorizationMode, func(value string) error {
		if authorizationMode.Value().SetsValue() {
			return requiredText(value)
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
