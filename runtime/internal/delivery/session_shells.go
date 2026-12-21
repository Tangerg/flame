package delivery

import (
	"context"
	"errors"
	"iter"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	sessionShellsList      Name = "shells.list"
	sessionShellsSubscribe Name = "shells.watch"
	sessionShellsStop      Name = "shells.stop"
	sessionShellsRelease   Name = "shells.release"
)

type sessionShells interface {
	RetainedForSession(string) []session.Shell
	ObserveOutput(sessionID, shellID string, offset int64) (session.Shell, session.ShellOutput, <-chan struct{}, error)
	Stop(sessionID, id string) (session.Shell, bool, error)
	Release(sessionID, id, version string) error
}

func registerSessionShells(registry *Registry) {
	missing, released := protocol.ErrNotFound, protocol.ErrOutputReleased
	registry.query(MethodMeta{Name: sessionShellsList, GoName: "ListShells", Errors: []protocol.ProblemKind{missing}}, (*Handler).ListShells)
	registry.subscription(MethodMeta{Name: sessionShellsSubscribe, GoName: "WatchShell", Errors: []protocol.ProblemKind{missing, released, protocol.ErrOffsetInvalid}}, (*Handler).WatchShell)
	registerExternalCommand(registry, MethodMeta{Name: sessionShellsStop, GoName: "StopShell", Errors: []protocol.ProblemKind{missing, released}}, protocol.ErrOutcomeUnknown, (*Handler).stopShell)
	registerExternalCommand(registry, MethodMeta{Name: sessionShellsRelease, GoName: "ReleaseShell", Errors: []protocol.ProblemKind{missing, protocol.ErrShellRunning}}, protocol.ErrEffectUnresolved, (*Handler).releaseShell)
}

func (s *Handler) shellSession(ctx context.Context, id string) (identity.SessionID, error) {
	sessionID, err := sessionParameter(id)
	if err != nil {
		return sessionID, err
	}
	_, err = s.sessions.Get(ctx, sessionID)
	return sessionID, wireSessionErr(err)
}

func (s *Handler) ListShells(ctx context.Context, in protocol.ListShellsRequest) (*protocol.Page[protocol.Shell], error) {
	id, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	var rows []protocol.Shell
	for _, shell := range s.sessionShells.RetainedForSession(id.String()) {
		if in.ShellID != "" && in.ShellID != shell.ID || in.RunID != "" && shell.RunID != in.RunID {
			continue
		}
		value := presentShell(shell)
		if in.State == "" || value.State == in.State {
			rows = append(rows, value)
		}
	}
	return catalogPage(ctx, s, rows, sessionShellsList, in.PageQuery, []string{in.SessionID, in.RunID, in.ShellID, string(in.State)}, func(sh protocol.Shell) string { return sh.ID })
}

func presentShell(shell session.Shell) protocol.Shell {
	out := protocol.Shell{ID: shell.ID, Version: shell.Version, SessionID: shell.SessionID, RunID: shell.RunID, ItemID: shell.ItemID, Title: shell.Title, State: protocol.ShellRunning, First: "0", Next: strconv.FormatInt(shell.Next, 10)}
	if shell.Stopping {
		out.State = protocol.ShellStopping
	}
	if exit := shell.Exit; exit != nil {
		out.State = protocol.ShellExited
		out.EndedAt = &exit.EndedAt
		switch {
		case exit.Code >= 0:
			out.ExitCode = &exit.Code
		case exit.Signal != "":
			out.Signal = exit.Signal
		default:
			out.State = protocol.ShellLost
		}
	}
	return out
}

func (s *Handler) WatchShell(ctx context.Context, in protocol.WatchShellRequest) (*protocol.ShellStart, iter.Seq2[protocol.ShellEvent, error], error) {
	id, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, nil, err
	}
	var offset int64
	if in.Offset != "" {
		offset, err = strconv.ParseInt(in.Offset, 10, 64)
		if err != nil || offset < 0 {
			return nil, nil, protocol.ErrOffsetInvalid
		}
	}
	read := func(at int64) (session.Shell, session.ShellOutput, <-chan struct{}, error) {
		return s.sessionShells.ObserveOutput(id.String(), in.ShellID, at)
	}
	initial, first, ready, readErr := read(offset)
	if first.ShellID == "" {
		return nil, nil, wireShellError(readErr)
	}
	ack := &protocol.ShellStart{Shell: presentShell(initial), From: strconv.FormatInt(offset, 10)}
	// Each observer drains the original spool. A known exit never skips the
	// remaining pages, and an empty first page acknowledges the current tail.
	return ack, func(yield func(protocol.ShellEvent, error) bool) {
		current, page, changed, err := initial, first, ready, readErr
		firstPage := true
		for ctx.Err() == nil {
			if page.ShellID == "" {
				yield(protocol.ShellEvent{}, wireShellError(err))
				return
			}
			data := protocol.ShellData{ShellID: page.ShellID, Offset: strconv.FormatInt(page.Offset, 10), Next: strconv.FormatInt(page.NextOffset, 10), Channel: protocol.ShellCombined, Bytes: []byte(page.Text), HasMore: page.HasMore}
			if page.HasMore && page.NextOffset == page.Offset {
				yield(protocol.ShellEvent{}, protocol.NewFailure(protocol.ErrUnavailable, "the shell output is unreadable", err))
				return
			}
			if (firstPage || len(data.Bytes) > 0) && !yield(protocol.ShellEvent{Data: &data}, nil) {
				return
			}
			firstPage = false
			if !page.HasMore {
				if err != nil && page.Exit == nil && changed == nil {
					yield(protocol.ShellEvent{}, protocol.NewFailure(protocol.ErrUnavailable, "shell output cannot be observed", err))
					return
				}
				if page.Exit != nil {
					final := presentShell(current)
					exit := &protocol.ShellExit{ShellID: page.ShellID, Next: data.Next, State: final.State, ExitCode: final.ExitCode, Signal: final.Signal}
					exit.EndedAt = page.Exit.EndedAt
					if err != nil {
						exit.Problem = new(protocol.NewFailure(protocol.ErrOutcomeUnknown, "shell output or process cleanup could not be confirmed").Problem())
					}
					yield(protocol.ShellEvent{Exit: exit}, nil)
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-changed:
				}
			}
			current, page, changed, err = read(page.NextOffset)
		}
	}, nil
}

func (s *Handler) stopShell(ctx context.Context, in protocol.StopShellRequest) (*protocol.Shell, error) {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	shell, _, err := s.sessionShells.Stop(sessionID.String(), in.ShellID)
	if err != nil {
		return nil, wireShellError(err)
	}
	return new(presentShell(shell)), nil
}

func (s *Handler) releaseShell(ctx context.Context, in protocol.ReleaseShellRequest) (*protocol.Removed, error) {
	sessionID, err := s.shellSession(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.Version == "" {
		return nil, protocol.ErrInvalidParams
	}
	err = s.sessionShells.Release(sessionID.String(), in.ShellID, in.Version)
	switch {
	case errors.Is(err, session.ErrShellNotFound):
		return nil, protocol.ErrNotFound
	case errors.Is(err, session.ErrShellChanged):
		return nil, protocol.ErrVersionConflict
	case errors.Is(err, session.ErrShellRunning):
		return nil, protocol.ErrShellRunning
	case err != nil:
		return nil, protocol.NewFailure(protocol.ErrEffectUnresolved, "shell cleanup could not be confirmed", err)
	}
	return &protocol.Removed{ID: in.ShellID, RemovedAt: time.Now().UTC()}, nil
}

func wireShellError(err error) error {
	switch {
	case errors.Is(err, session.ErrShellNotFound):
		return protocol.NewFailure(protocol.ErrOutputReleased, "the shell is unavailable in this session", err)
	case errors.Is(err, session.ErrShellOffset):
		return protocol.NewFailure(protocol.ErrOffsetInvalid, err.Error(), err)
	default:
		return protocol.NewFailure(protocol.ErrOutcomeUnknown, "shell state could not be confirmed", err)
	}
}
