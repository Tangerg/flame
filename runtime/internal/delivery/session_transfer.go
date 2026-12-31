package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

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

func (h *handler) commitExport(ctx context.Context, in protocol.ExportHistoryRequest, outcome atomicOutcome) error {
	document, err := h.prepareExport(ctx, in)
	if err != nil {
		return err
	}
	return outcome.complete.Commit(ctx, func(ctx context.Context) ([]byte, error) {
		file, err := h.publishContent(ctx, in.SessionKey, document.purpose, document.name, document.media, document.data)
		if err != nil {
			return nil, err
		}
		document.File = file
		return encodeAtomicResult(outcome.method, &document.Exported)
	})
}

func (h *handler) prepareExport(ctx context.Context, in protocol.ExportHistoryRequest) (*exportDocument, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	out := &exportDocument{Exported: protocol.Exported{SessionKey: in.SessionKey, Format: in.Format}}
	if in.Format == protocol.ExportTrajectory {
		err = h.exportTrajectory(ctx, id, in, out)
	} else {
		err = h.exportSession(ctx, id, in, out)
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

func (h *handler) exportTrajectory(ctx context.Context, id identity.SessionID, in protocol.ExportHistoryRequest, out *exportDocument) error {
	release, err := h.Sessions.ClaimIdleSession(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	x := trajectoryExport{handler: h}
	x.out = protocol.Trajectory{Format: protocol.TrajectoryFormat, Revision: protocol.Version, SessionKey: in.SessionKey}
	x.items = h.items()
	x.items.reference = x.blobs.reference
	children := in.IncludeChildren != nil && *in.IncludeChildren
	if err := h.Queries.ExportTrajectory(ctx, id, in.HistoryID, children, &x); err != nil {
		return err
	}
	x.out.ObservedAt = time.Now().UTC()
	x.sortTimeline()
	x.out.Blobs = x.blobs.values
	out.CreatedAt = x.out.ObservedAt
	out.ThroughRunID = x.throughRunID
	data, err := encodeExport(&x.out)
	if err != nil {
		return err
	}
	out.purpose, out.name, out.media, out.data = protocol.ContentTrajectory, in.SessionID+".trajectory.json", "application/json", data
	return nil
}

func (h *handler) exportSession(ctx context.Context, id identity.SessionID, in protocol.ExportHistoryRequest, out *exportDocument) error {
	snapshot, err := h.Sessions.ExportSession(ctx, id, in.HistoryID)
	if err != nil {
		return err
	}
	includeChildren := in.Format == protocol.ExportArchive || in.IncludeChildren != nil && *in.IncludeChildren
	art, err := makeArchive(ctx, snapshot, includeChildren)
	if err != nil {
		return protocol.NewFailure(protocol.ErrArchiveInvalid, err.Error(), err)
	}
	out.ThroughRunID = snapshot.Info.LastRootID().String()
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
			return wireArchiveError(portable.Revision, err)
		}
		out.purpose, out.name, out.media, out.data = protocol.ContentArchive, in.SessionID+".flame.json", "application/json", data
		return nil
	}
	document, err := h.PluginCalls.RenderSessionMarkdown(ctx, id, data)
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
