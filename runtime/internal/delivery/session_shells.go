package delivery

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

const (
	sessionShellsList    Name = "sessions.shells.list"
	sessionShellsRead    Name = "sessions.shells.read"
	sessionShellsStop    Name = "sessions.shells.stop"
	sessionShellsRelease Name = "sessions.shells.release"
)

type sessionShells interface {
	RetainedForSession(string) []session.Shell
	Read(sessionID, shellID string, offset int64) (session.ShellOutput, error)
	Kill(sessionID, shellID string) (bool, error)
	Release(sessionID, shellID string) error
}

func registerSessionShells(registry *Registry) {
	registry.query(MethodMeta{
		Name: sessionShellsList, GoName: "ListSessionShells",
		Errors: []string{protocol.ErrSessionNotFound.Error()},
	}, (*Handler).ListSessionShells)
	registry.query(MethodMeta{
		Name: sessionShellsRead, GoName: "ReadSessionShell",
		Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrShellNotFound.Error()},
	}, (*Handler).ReadSessionShell)
	registry.commandAck(MethodMeta{
		Name: sessionShellsStop, GoName: "StopSessionShell",
		Errors:      []string{protocol.ErrSessionNotFound.Error(), protocol.ErrShellNotFound.Error()},
		Idempotency: idempotencyOwnerResponse,
	}, (*Handler).StopSessionShell)
	registry.commandAck(MethodMeta{
		Name: sessionShellsRelease, GoName: "ReleaseSessionShell",
		Errors:      []string{protocol.ErrSessionNotFound.Error(), protocol.ErrShellNotFound.Error(), protocol.ErrSessionBusy.Error()},
		Idempotency: idempotencyOwnerResponse,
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

func (s *Handler) ListSessionShells(ctx context.Context, in protocol.GetSessionRequest) (*protocol.Page[protocol.SessionShell], error) {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	retained := s.sessionShells.RetainedForSession(sessionID.String())
	data := make([]protocol.SessionShell, len(retained))
	for i, shell := range retained {
		data[i] = protocol.SessionShell{ID: shell.ID, Command: shell.Command, Directory: shell.Directory, StartedAt: shell.StartedAt, Exit: presentShellExit(shell.Exit)}
	}
	return protocol.NewPage(data), nil
}

func (s *Handler) ReadSessionShell(ctx context.Context, in protocol.ReadSessionShellRequest) (*protocol.SessionShellOutput, error) {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	page, err := s.sessionShells.Read(sessionID.String(), in.ShellID, in.Offset)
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
	}
	return out, nil
}

func (s *Handler) StopSessionShell(ctx context.Context, in protocol.SessionShellRequest) error {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return err
	}
	_, err = s.sessionShells.Kill(sessionID.String(), in.ShellID)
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
