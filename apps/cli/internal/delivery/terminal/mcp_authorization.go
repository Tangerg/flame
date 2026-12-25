package terminal

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	mcpAuthorizationCommand = "mcp-auth"
	followSignIn            = "follow the sign-in to "
)

type mcpAuthorizationStart struct {
	target    protocol.MCPServerTarget
	commandID authoring.CommandID
	replay    authoring.ReplayGuard
}

func (m *mcpScreens) AuthorizeMCPServer(argument string) error {
	label := strings.TrimSpace(argument)
	original, recovering := m.pendingAuthorizationStarts[label]
	if !recovering {
		guard, err := m.replayPolicy.NewGuard()
		if err != nil {
			return err
		}
		original = mcpAuthorizationStart{commandID: mutation.NewCommandID(), replay: guard}
	}
	presentation := m.session.context
	doing := "starting the sign-in to " + label
	if recovering {
		doing = "checking the sign-in to " + label
	}
	started := m.tasks.announcing(m, doing).admissionMutation(mcpAuthorizationOperation,
		func(ctx context.Context) (mcp.AuthorizationReference, error) {
			mode, err := m.replayPolicy.Delivery(original.replay, recovering)
			if err != nil {
				return mcp.AuthorizationReference{}, err
			}
			if !recovering {
				server, err := m.server(ctx, label)
				if err != nil {
					return mcp.AuthorizationReference{}, err
				}
				if server.CurrentAttemptID != "" {
					return mcp.AuthorizationReference{ID: server.CurrentAttemptID, Server: server.ID}, nil
				}
				original.target = mcp.Target(server)
			}
			return m.service.StartAuthorization(ctx, original.commandID, original.target, mode)
		},
		func(reference mcp.AuthorizationReference, err error) {
			if original.target.Version != "" && mutation.AcknowledgementUncertain(err) ||
				(recovering && errors.Is(err, authoring.ErrCommandNotDispatched)) {
				m.pendingAuthorizationStarts[label] = original
				m.warn("the sign-in to " + label + " is not confirmed, repeat it with /" + mcpAuthorizationCommand + " " + label)
				return
			}
			delete(m.pendingAuthorizationStarts, label)
			if err != nil {
				if mutation.OutcomeUnknown(err) {
					m.warn("it is not known whether the sign-in to " + label + " has started: " + err.Error())
				} else {
					warnFailed(m, "start the sign-in to "+label, err)
				}
				return
			}
			view := &readerQuery{}
			if m.session.context.current(presentation) {
				m.reader.open(view, paragraphDocument("MCP authorization", "reading authorization status", []string{
					"attempt  " + reference.ID,
					"server   " + conversation.MCPServerName(reference.Server),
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
				warnFailed(m, followSignIn+conversation.MCPServerName(reference.Server), err)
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
		warnFailed(m, followSignIn+conversation.MCPServerName(reference.Server), mcpAuthorizationOperation.busy())
	}
}

func (m *mcpScreens) tellSignIn(attempt protocol.MCPAuthorization) {
	server := conversation.MCPServerName(attempt.ServerID)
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
		"server   " + conversation.MCPServerName(attempt.ServerID),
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
