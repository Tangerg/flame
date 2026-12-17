package delivery

import (
	"context"
	"encoding/base64"
	"errors"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	sessionShellsList      Name = "sessions.shells.list"
	sessionShellsSubscribe Name = "sessions.shells.subscribe"
	sessionShellsStop      Name = "sessions.shells.stop"
	sessionShellsRelease   Name = "sessions.shells.release"
)

type sessionShells interface {
	RetainedForSession(string) []session.Shell
	ObserveOutput(sessionID, shellID string, offset int64) (session.ShellOutput, <-chan struct{}, error)
	Stop(sessionID, shellID string) (bool, error)
	Release(sessionID, shellID string) error
}

func registerSessionShells(registry *Registry) {
	registry.query(MethodMeta{
		Name: sessionShellsList, GoName: "ListSessionShells",
		Errors: []string{protocol.ErrSessionNotFound.Error()},
	}, (*Handler).ListSessionShells)
	registry.subscription(MethodMeta{
		Name: sessionShellsSubscribe, GoName: "SubscribeSessionShell",
		Acknowledgement: []AcknowledgementMatch{
			{Request: "sessionId", Result: "sessionId", Compare: AcknowledgementEcho},
			{Request: "shellId", Result: "shellId", Compare: AcknowledgementEcho},
		},
		Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrShellNotFound.Error()},
	}, (*Handler).SubscribeSessionShell)
	registry.commandAck(MethodMeta{
		Name: sessionShellsStop, GoName: "StopSessionShell",
		Errors:      []string{protocol.ErrSessionNotFound.Error(), protocol.ErrShellNotFound.Error()},
		Idempotency: idempotencyNone,
	}, (*Handler).StopSessionShell)
	registry.commandAck(MethodMeta{
		Name: sessionShellsRelease, GoName: "ReleaseSessionShell",
		Errors:      []string{protocol.ErrSessionNotFound.Error(), protocol.ErrShellNotFound.Error(), protocol.ErrSessionBusy.Error()},
		Idempotency: idempotencyNone,
	}, (*Handler).ReleaseSessionShell)
}

func (s *Handler) shellSession(ctx context.Context, id string) (identity.SessionID, error) {
	sessionID, err := sessionParameter(id)
	if err != nil {
		return sessionID, err
	}
	_, err = s.sessions.Get(ctx, sessionID)
	return sessionID, wireSessionErr(err)
}

func (s *Handler) ListSessionShells(ctx context.Context, in protocol.GetSessionRequest) (*protocol.List[protocol.SessionShell], error) {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	retained := s.sessionShells.RetainedForSession(sessionID.String())
	data := make([]protocol.SessionShell, len(retained))
	for i, shell := range retained {
		data[i] = protocol.SessionShell{ID: shell.ID, Command: shell.Command, Directory: shell.Directory, StartedAt: shell.StartedAt, Exit: presentShellExit(shell.Exit)}
	}
	return protocol.NewList(data), nil
}

func presentShellOutput(page session.ShellOutput, err error) (*protocol.SessionShellOutput, error) {
	if errors.Is(err, session.ErrShellNotFound) || errors.Is(err, session.ErrShellOffset) {
		return nil, wireShellError(err)
	}
	out := &protocol.SessionShellOutput{
		ShellID: page.ShellID, Base64: base64.StdEncoding.EncodeToString([]byte(page.Text)),
		Offset: page.Offset, NextOffset: page.NextOffset, HasMore: page.HasMore,
		Dropped: page.Dropped, Exit: presentShellExit(page.Exit),
	}
	if err != nil {
		out.Issue = err.Error()
		if page.NextOffset == page.Offset {
			out.HasMore = false
		}
	}
	return out, nil
}

func (s *Handler) SubscribeSessionShell(ctx context.Context, in protocol.ReadSessionShellRequest) (*protocol.SessionShellRequest, iter.Seq2[protocol.SessionShellOutput, error], error) {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, nil, err
	}
	read := func(offset int64) (*protocol.SessionShellOutput, <-chan struct{}, error) {
		page, changed, err := s.sessionShells.ObserveOutput(sessionID.String(), in.ShellID, offset)
		out, err := presentShellOutput(page, err)
		return out, changed, err
	}
	first, ready, err := read(in.Offset)
	if err != nil {
		return nil, nil, err
	}
	// Each subscriber reads from the spool at its own pace. Nothing queues
	// output while a slow client is blocked delivering a page.
	ack := in.SessionShellRequest
	return &ack, func(yield func(protocol.SessionShellOutput, error) bool) {
		page, changed := first, ready
		for ctx.Err() == nil {
			if !yield(*page, nil) || page.Terminal() {
				return
			}
			if !page.HasMore {
				select {
				case <-ctx.Done():
					return
				case <-changed:
				}
			}
			var readErr error
			page, changed, readErr = read(page.NextOffset)
			if readErr != nil {
				yield(protocol.SessionShellOutput{}, readErr)
				return
			}
		}
	}, nil
}

func (s *Handler) StopSessionShell(ctx context.Context, in protocol.SessionShellRequest) error {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return err
	}
	_, err = s.sessionShells.Stop(sessionID.String(), in.ShellID)
	return wireShellError(err)
}

func (s *Handler) ReleaseSessionShell(ctx context.Context, in protocol.SessionShellRequest) error {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return err
	}
	return wireShellError(s.sessionShells.Release(sessionID.String(), in.ShellID))
}

func wireShellError(err error) error {
	switch {
	case errors.Is(err, session.ErrShellNotFound):
		return protocol.NewFailure(protocol.ErrShellNotFound, "the shell is unavailable in this session", err)
	case errors.Is(err, session.ErrShellOffset):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	case errors.Is(err, session.ErrShellRunning):
		return protocol.NewFailure(protocol.ErrSessionBusy, "the shell must finish before its log can be released", err)
	default:
		return err
	}
}

func presentShellExit(exit *session.ShellExit) *protocol.ShellExit {
	if exit == nil {
		return nil
	}
	return &protocol.ShellExit{Code: exit.Code, Info: exit.Info, Killed: exit.Killed, DurationMillis: exit.Duration.Milliseconds()}
}
