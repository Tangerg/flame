package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/kit"
)

type mcpFormStep uint8

const (
	mcpFormGeneral mcpFormStep = iota + 1
	mcpFormHTTP
	mcpFormStdio
	mcpFormPolicy
)

type mcpFormState uint8

const (
	mcpFormEditing mcpFormState = iota + 1
	mcpFormPending
	mcpFormUncertain
	mcpFormBlocked
	mcpFormClosed
)

type mcpFormResult struct {
	probe     protocol.ProbeState
	probeName string
}

type mcpFormSubmission struct {
	label string
	// The admitted snapshot outlives UI cleanup; a retry must never read the live
	// draft or allocate another command identity.
	work func(context.Context, bool) (mcpFormResult, error)
}

type mcpFormFlow struct {
	programs     []protocol.Executable
	workspaceID  string
	mode         mcpFormMode
	server       protocol.MCPServer
	draft        mcpFormDraft
	step         mcpFormStep
	secretFields []*base.Editor
	state        mcpFormState
	submission   *mcpFormSubmission
	dialog       *base.Dialog
	view         *kit.Form
}

func newMCPFormFlow(mode mcpFormMode, server protocol.MCPServer) *mcpFormFlow {
	return &mcpFormFlow{
		mode: mode, server: server, draft: newMCPFormDraft(mode, server), step: mcpFormGeneral, state: mcpFormEditing,
	}
}

func (m *mcpFormFlow) replacesConnection() bool {
	return m.mode != mcpFormUpdate || m.draft.replaceConnection
}

func (m *mcpFormFlow) connectionStep() mcpFormStep {
	if m.draft.transport == protocol.MCPTransportStdio {
		return mcpFormStdio
	}
	return mcpFormHTTP
}

func (m *mcpFormFlow) advance() bool {
	if m.state != mcpFormEditing {
		return false
	}
	switch m.step {
	case mcpFormGeneral:
		if m.replacesConnection() {
			m.step = m.connectionStep()
		} else {
			m.step = mcpFormPolicy
		}
		return true
	case mcpFormHTTP, mcpFormStdio:
		m.step = mcpFormPolicy
		return true
	default:
		return false
	}
}

func (m *mcpFormFlow) back() bool {
	if m.state != mcpFormEditing {
		return false
	}
	switch m.step {
	case mcpFormHTTP, mcpFormStdio:
		m.step = mcpFormGeneral
		return true
	case mcpFormPolicy:
		if m.replacesConnection() {
			m.step = m.connectionStep()
		} else {
			m.step = mcpFormGeneral
		}
		return true
	default:
		return false
	}
}

func (m *mcpFormFlow) progress() (int, int, string) {
	total := 2
	if m.replacesConnection() {
		total = 3
	}
	switch m.step {
	case mcpFormGeneral:
		return 1, total, "General"
	case mcpFormHTTP:
		return 2, total, "HTTP connection"
	case mcpFormStdio:
		return 2, total, "stdio connection"
	default:
		return total, total, "Tool policy"
	}
}

func (m *mcpFormFlow) prepare(service MCPManagement, policy mutation.ReplayPolicy) (*mcpFormSubmission, error) {
	if m.state == mcpFormUncertain {
		return m.submission, nil
	}
	if m.state != mcpFormEditing {
		return nil, nil
	}
	if m.mode == mcpFormUpdate {
		update, changed, err := m.draft.update(m.server)
		if err != nil || !changed {
			return nil, err
		}
		return newMCPFormMutation("updating MCP server "+mcp.ServerLabel(m.server), policy,
			func(ctx context.Context, commandID authoring.CommandID, mode mutation.Delivery) (mcpFormResult, error) {
				return mcpFormResult{}, service.UpdateServer(ctx, commandID, update, mode)
			})
	}
	candidate, err := m.draft.candidate()
	if err != nil {
		return nil, err
	}
	if m.mode == mcpFormProbe {
		return newMCPFormMutation("testing MCP candidate "+candidate.Name, policy, func(ctx context.Context, id authoring.CommandID, mode mutation.Delivery) (mcpFormResult, error) {
			state, err := service.TestServer(ctx, id, candidate, mode)
			return mcpFormResult{probe: state, probeName: candidate.Name}, err
		})
	}
	return newMCPFormMutation("creating MCP server "+candidate.Name, policy,
		func(ctx context.Context, commandID authoring.CommandID, mode mutation.Delivery) (mcpFormResult, error) {
			return mcpFormResult{}, service.CreateServer(ctx, commandID, candidate, mode)
		})
}

func newMCPFormMutation(label string, policy mutation.ReplayPolicy, change func(context.Context, authoring.CommandID, mutation.Delivery) (mcpFormResult, error)) (*mcpFormSubmission, error) {
	guard, err := policy.NewGuard()
	if err != nil {
		return nil, err
	}
	commandID := mutation.NewCommandID()
	return &mcpFormSubmission{
		label: label,
		work: func(ctx context.Context, retained bool) (mcpFormResult, error) {
			mode, err := policy.Delivery(guard, retained)
			if err != nil {
				return mcpFormResult{}, err
			}
			return change(ctx, commandID, mode)
		},
	}, nil
}

func (m *mcpFormFlow) admitted(submission *mcpFormSubmission) {
	m.submission, m.state = submission, mcpFormPending
}

func (m *mcpFormFlow) settle(err error) {
	if m.state != mcpFormPending {
		return
	}
	switch {
	case err == nil:
		m.close()
	case mutation.AcknowledgementUncertain(err):
		m.state = mcpFormUncertain
	case mutation.OutcomeUnknown(err):
		m.state = mcpFormBlocked
	default:
		m.state, m.submission = mcpFormEditing, nil
	}
}

func (m *mcpFormFlow) close() {
	m.state, m.submission = mcpFormClosed, nil
	m.clearSecrets()
	if m.dialog != nil {
		m.dialog.Dismiss()
		m.dialog = nil
	}
	m.view = nil
}

func (m *mcpFormFlow) feedback(message string) {
	m.view.Controller().SetTitle(message)
	m.dialog.SetDescription(message)
}

func (m *mcpFormFlow) clearSecrets() {
	m.draft.authorization, m.draft.headers, m.draft.environment, m.draft.arguments = "", "", "", ""
	for _, field := range m.secretFields {
		field.Session().Reset("")
	}
	clear(m.secretFields)
	m.secretFields = nil
}
