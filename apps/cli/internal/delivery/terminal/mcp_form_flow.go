package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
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
	mcpFormClosed
)

type mcpFormResult struct {
	tested string
	status protocol.MCPStatus
}

// mcpFormSubmission has values of its own, because closing the form clears the
// draft.
type mcpFormSubmission struct {
	text wording
	work func(context.Context) (mcpFormResult, error)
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
	dialog       *control.Dialog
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

func (m *mcpFormFlow) progress() (step, total int) {
	total = 2
	if m.replacesConnection() {
		total = 3
	}
	switch m.step {
	case mcpFormGeneral:
		return 1, total
	case mcpFormHTTP, mcpFormStdio:
		return 2, total
	default:
		return total, total
	}
}

// prepare returns nil when there is nothing to change.
func (m *mcpFormFlow) prepare(service MCPManagement) (*mcpFormSubmission, error) {
	if m.mode == mcpFormUpdate {
		update, changed, err := m.draft.update(m.server)
		if err != nil || !changed {
			return nil, err
		}
		server := "the MCP server " + m.server.Name
		return &mcpFormSubmission{
			text: wording{doing: "changing " + server, done: "changed " + server, do: "change " + server},
			work: func(ctx context.Context) (mcpFormResult, error) {
				return mcpFormResult{}, service.UpdateServer(ctx, update)
			},
		}, nil
	}
	candidate, err := m.draft.candidate()
	if err != nil {
		return nil, err
	}
	server := "the MCP server " + candidate.Name
	if m.mode == mcpFormProbe {
		return &mcpFormSubmission{
			text: wording{doing: "testing " + server, do: "test " + server},
			work: func(ctx context.Context) (mcpFormResult, error) {
				status, err := service.TestServer(ctx, candidate)
				return mcpFormResult{tested: candidate.Name, status: status}, err
			},
		}, nil
	}
	return &mcpFormSubmission{
		text: wording{doing: "creating " + server, done: "created " + server, do: "create " + server},
		work: func(ctx context.Context) (mcpFormResult, error) {
			return mcpFormResult{}, service.CreateServer(ctx, candidate)
		},
	}, nil
}

func (m *mcpFormFlow) close() {
	m.state = mcpFormClosed
	m.clearSecrets()
	if m.dialog != nil {
		m.dialog.Dismiss()
		m.dialog = nil
	}
}

func (m *mcpFormFlow) clearSecrets() {
	m.draft.authorization, m.draft.headers, m.draft.environment, m.draft.arguments = "", "", "", ""
	for _, field := range m.secretFields {
		field.Session().Reset("")
	}
	clear(m.secretFields)
	m.secretFields = nil
}
