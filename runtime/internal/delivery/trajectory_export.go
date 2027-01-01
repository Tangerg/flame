package delivery

import (
	"bytes"
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type archiveBlobs struct {
	captured map[string]bool
	values   []protocol.ArchiveBlob
}

func (b *archiveBlobs) exchange(_ context.Context, _ exchangeSource, data []byte) (*protocol.Content, error) {
	return new(b.add(protocol.Content{Purpose: protocol.ContentResult, MediaType: exchangeMediaType}, data)), nil
}

func archiveReference(_ context.Context, _ protocol.SessionKey, _ string, _ int, meta protocol.Content, data []byte) (*protocol.Content, error) {
	return new(archiveContent(meta, data)), nil
}

func archiveContent(meta protocol.Content, data []byte) protocol.Content {
	meta.SHA256 = protocol.ContentDigest(data)
	meta.Ref, meta.Bytes = meta.SHA256, strconv.Itoa(len(data))
	return meta
}

func (b *archiveBlobs) reference(_ context.Context, _ protocol.SessionKey, _ string, _ int, meta protocol.Content, data []byte) (*protocol.Content, error) {
	return new(b.add(meta, data)), nil
}

func (b *archiveBlobs) add(meta protocol.Content, data []byte) protocol.Content {
	if b.captured == nil {
		b.captured = make(map[string]bool)
	}
	ref := archiveContent(meta, data)
	if !b.captured[ref.SHA256] {
		b.values = append(b.values, protocol.ArchiveBlob{SHA256: ref.SHA256, Bytes: ref.Bytes, MediaType: ref.MediaType, Data: data})
		b.captured[ref.SHA256] = true
	}
	return ref
}

type encodedSizeLimit struct {
	remaining int
	data      bytes.Buffer
}

func (l *encodedSizeLimit) Write(value []byte) (int, error) {
	if len(value) > l.remaining {
		return 0, sessions.ErrExportTooLarge
	}
	l.remaining -= len(value)
	return l.data.Write(value)
}
