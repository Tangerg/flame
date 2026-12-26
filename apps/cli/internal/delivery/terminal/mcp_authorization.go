package terminal

import (
	"context"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	mcpAuthorizationCommand = "mcp-auth"
	followSignIn            = "follow the sign-in to "
)

func (m *mcpScreens) AuthorizeMCPServer(argument string) error {
	label := strings.TrimSpace(argument)
	presentation := m.session.context
	started := m.tasks.announcing(m, "starting the sign-in to "+label).admissionMutation(mcpAuthorizationOperation,
		func(ctx context.Context) (mcp.AuthorizationReference, error) {
			server, err := m.server(ctx, label)
			if err != nil {
				return mcp.AuthorizationReference{}, err
			}
			if server.CurrentAttemptID != "" {
				return mcp.AuthorizationReference{ID: server.CurrentAttemptID, Server: server.Name}, nil
			}
			return m.service.StartAuthorization(ctx, mcp.Target(server))
		},
		func(reference mcp.AuthorizationReference, err error) {
			if err != nil {
				warnFailed(m, "start the sign-in to "+label, err)
				return
			}
			view := &readerQuery{}
			if m.session.context.current(presentation) {
				m.reader.open(view, paragraphDocument("MCP authorization", "reading authorization status", []string{
					"attempt  " + reference.ID,
					"server   " + reference.Server,
				}))
			}
			m.observeMCPAuthorization(reference, view, "")
		},
	)
	if !started {
		return mcpAuthorizationOperation.busy()
	}
	return nil
}

func (m *mcpScreens) observeMCPAuthorization(reference mcp.AuthorizationReference, view *readerQuery, observed string) {
	started := m.tasks.application(mcpAuthorizationOperation,
		retry.UntilReached(func(ctx context.Context) (protocol.MCPAuthDetail, error) {
			return m.service.WaitForAuthorization(ctx, reference, observed)
		}),
		func(attempt protocol.MCPAuthDetail, err error) {
			if err != nil {
				warnFailed(m, followSignIn+reference.Server, err)
				return
			}
			m.reader.update(view, mcpAuthorizationDocument(attempt))
			if attempt.Attempt.FinishedAt == nil {
				m.observeMCPAuthorization(reference, view, attempt.Attempt.Version)
				return
			}
			m.tellSignIn(attempt.Attempt)
		},
	)
	if !started {
		warnFailed(m, followSignIn+reference.Server, mcpAuthorizationOperation.busy())
	}
}

func (m *mcpScreens) tellSignIn(attempt protocol.MCPAuthorization) {
	server := attempt.Server
	if attempt.State == protocol.MCPAuthorizationConnected {
		m.tell("signed in to " + server)
		return
	}
	notice := "the sign-in to " + server + " " + string(attempt.State)
	if attempt.Problem != nil {
		notice += ": " + failure.Explain(attempt.Problem)
	}
	m.warn(notice)
}

func mcpAuthorizationDocument(detail protocol.MCPAuthDetail) readerDocument {
	attempt := detail.Attempt
	lines := []string{
		"attempt  " + attempt.ID,
		"server   " + attempt.Server,
		"status   " + string(attempt.State),
		"started  " + attempt.CreatedAt.Format(time.RFC3339),
	}
	if attempt.FinishedAt != nil {
		lines = append(lines, "finished "+attempt.FinishedAt.Format(time.RFC3339))
	}
	if attempt.Problem != nil {
		lines = append(lines, "problem  "+failure.Explain(attempt.Problem))
	}
	if detail.AuthorizationURL != "" {
		lines = append(lines, "Open this address to sign in", detail.AuthorizationURL)
	}
	return paragraphDocument("MCP authorization", string(attempt.State), lines)
}
