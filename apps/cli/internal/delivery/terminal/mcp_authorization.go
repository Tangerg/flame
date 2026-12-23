package terminal

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const mcpAuthorizationCommand = "mcp-auth"

type mcpAuthorizationStart struct {
	target    protocol.MCPServerTarget
	commandID authoring.CommandID
	replay    authoring.ReplayGuard
}

func (m *mcpScreens) AuthorizeMCPServer(argument string) error {
	if strings.TrimSpace(argument) == "" {
		return errors.New("usage: /" + mcpAuthorizationCommand + " <server>")
	}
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
	started := m.tasks.admissionMutation(mcpAuthorizationOperation,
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
				m.message("MCP authorization outcome unknown · repeat /" + mcpAuthorizationCommand + " " + label + ": " + err.Error())
				return
			}
			delete(m.pendingAuthorizationStarts, label)
			if err != nil {
				if mutation.OutcomeUnknown(err) {
					m.message("MCP authorization outcome unknown · could not recover " + label + ": " + err.Error())
				} else {
					m.message("start MCP authorization failed: " + err.Error())
				}
				return
			}
			view := &readerQuery{status: "MCP authorization"}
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
		return errors.New("another MCP authorization is running")
	}
	if recovering {
		m.status.notify("checking original MCP authorization " + label)
	} else {
		m.status.notify("starting MCP authorization " + label)
	}
	return nil
}

func (m *mcpScreens) observeMCPAuthorization(reference mcp.AuthorizationReference, view *readerQuery, observed string) {
	started := m.tasks.application(mcpAuthorizationOperation,
		func(ctx context.Context) (protocol.MCPAuthDetail, error) {
			for failures := 1; ; failures++ {
				attempt, err := m.service.WaitForAuthorization(ctx, reference, observed)
				if err == nil || !retry.IsReconnectable(err) {
					return attempt, err
				}
				if err := runtimeRecoveryBackoff.Wait(ctx, failures); err != nil {
					return protocol.MCPAuthDetail{}, err
				}
			}
		},
		func(attempt protocol.MCPAuthDetail, err error) {
			if err != nil {
				m.message("observe MCP authorization failed: " + err.Error())
				return
			}
			m.reader.update(view, mcpAuthorizationDocument(attempt))
			if attempt.Attempt.FinishedAt == nil {
				m.observeMCPAuthorization(reference, view, attempt.Attempt.Version)
				return
			}
			m.message("MCP authorization " + string(attempt.Attempt.State) + format.Separator + attempt.Attempt.ServerID)
		},
	)
	if !started {
		m.message("could not observe MCP authorization " + reference.ID)
	}
}

func mcpAuthorizationDocument(detail protocol.MCPAuthDetail) readerDocument {
	attempt := detail.Attempt
	lines := []string{
		"attempt  " + attempt.ID,
		"server   " + attempt.ServerID,
		"status   " + string(attempt.State),
		"started  " + attempt.CreatedAt.Format(time.RFC3339),
	}
	if attempt.FinishedAt != nil {
		lines = append(lines, "finished "+attempt.FinishedAt.Format(time.RFC3339))
	}
	if attempt.Problem != nil {
		lines = append(lines, "problem  "+attempt.Problem.Message)
	}
	if detail.AuthorizationURL != "" {
		lines = append(lines, "Open this address to sign in", detail.AuthorizationURL)
	}
	return paragraphDocument("MCP authorization", string(attempt.State), lines)
}
