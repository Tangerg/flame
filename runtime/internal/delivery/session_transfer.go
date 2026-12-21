package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type exportDocument struct {
	protocol.Exported
	purpose     protocol.ContentPurpose
	name, media string
	data        []byte
}

func (s *Handler) commitExport(ctx context.Context, in protocol.ExportHistoryRequest, outcome atomicOutcome) error {
	document, err := s.prepareExport(ctx, in)
	if err != nil {
		return err
	}
	return outcome.complete.Commit(ctx, func(tx context.Context) ([]byte, error) {
		file, err := s.publishSessionContent(tx, in.SessionKey, document.purpose, document.name, document.media, document.data)
		if err != nil {
			return nil, err
		}
		document.File = file
		return encodeAtomicResult(outcome.method, &document.Exported)
	})
}

func (s *Handler) prepareExport(ctx context.Context, in protocol.ExportHistoryRequest) (*exportDocument, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.HistoryID == "" || in.Format != protocol.ExportArchive && in.Format != protocol.ExportMarkdown && in.Format != protocol.ExportTrajectory {
		return nil, protocol.ErrInvalidParams
	}
	out := &exportDocument{Exported: protocol.Exported{SessionKey: in.SessionKey, Format: in.Format}}
	if in.Format == protocol.ExportTrajectory {
		err = s.exportTrajectory(ctx, id, in, out)
	} else {
		err = s.exportSession(ctx, id, in, out)
	}
	switch {
	case errors.Is(err, run.ErrSessionBusy):
		return nil, protocol.ErrSessionBusy
	case errors.Is(err, sessions.ErrExportTooLarge):
		return nil, protocol.ErrExportTooLarge
	case err != nil:
		return nil, wireHistoryError(err)
	}
	return out, nil
}

func (s *Handler) exportTrajectory(ctx context.Context, id identity.SessionID, in protocol.ExportHistoryRequest, out *exportDocument) error {
	release, err := s.sessions.ClaimIdleSession(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	trace, err := s.trajectory(ctx, sessions.TrajectoryFilter{SessionID: id, HistoryID: in.HistoryID, RootsOnly: in.IncludeChildren == nil || !*in.IncludeChildren}, true)
	if err != nil {
		return err
	}
	out.CreatedAt = trace.ObservedAt
	for _, r := range trace.Runs {
		if r.ParentRunID == "" {
			out.ThroughRunID = r.ID
		}
	}
	data, err := encodeExport(trace)
	if err != nil {
		return err
	}
	out.purpose, out.name, out.media, out.data = "trajectory", in.SessionID+".trajectory.json", "application/json", data
	return nil
}

func (s *Handler) exportSession(ctx context.Context, id identity.SessionID, in protocol.ExportHistoryRequest, out *exportDocument) error {
	snapshot, err := s.sessions.ExportSession(ctx, id, in.HistoryID)
	if err != nil {
		return err
	}
	includeChildren := in.Format == protocol.ExportArchive || in.IncludeChildren != nil && *in.IncludeChildren
	art, err := makeArchive(ctx, snapshot, includeChildren)
	if err != nil {
		return protocol.NewFailure(protocol.ErrArchiveInvalid, err.Error(), err)
	}
	if last := snapshot.Info.LastRoot; last != nil {
		out.ThroughRunID = last.ID().String()
	}
	out.CreatedAt = art.ExportedAt
	data, err := encodeExport(art)
	if err != nil {
		return err
	}
	// Only publish archives which can be reconstructed by the receiver.
	if in.Format == protocol.ExportArchive {
		portable, err := loadArchive(data)
		if err != nil {
			return err
		}
		if _, err := decodeArchive(portable, snapshot.Info.Session.Workspace()); err != nil {
			return protocol.NewFailure(protocol.ErrArchiveInvalid, err.Error(), err)
		}
		out.purpose, out.name, out.media, out.data = "archive", in.SessionID+".flame.json", "application/json", data
		return nil
	}
	document, err := s.pluginCalls.RenderSessionMarkdown(ctx, id, data)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return protocol.NewFailure(protocol.ErrRendererUnavailable, fmt.Sprintf("render session: %v", err), err)
	}
	if len(document) > protocol.MaximumArchiveBytes {
		return protocol.ErrExportTooLarge
	}
	out.purpose, out.name, out.media, out.data = protocol.ContentResult, in.SessionID+".md", "text/markdown; charset=utf-8", []byte(document)
	return nil
}

func encodeExport(value any) ([]byte, error) {
	limit := &encodedSizeLimit{remaining: protocol.MaximumArchiveBytes}
	if err := json.MarshalWrite(limit, value, json.Deterministic(true)); err != nil {
		return nil, err
	}
	return limit.data.Bytes(), nil
}
