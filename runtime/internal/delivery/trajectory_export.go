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
	return new(b.add(data, exchangeMediaType)), nil
}

func (b *archiveBlobs) reference(_ context.Context, _ protocol.SessionKey, _ string, part int, data []byte, media, name string) (*protocol.Content, error) {
	ref := b.add(data, media)
	ref.Name = name
	if part >= 0 {
		ref.Purpose = protocol.ContentAttachment
	}
	return &ref, nil
}
func (b *archiveBlobs) add(data []byte, media string) protocol.Content {
	if b.captured == nil {
		b.captured = make(map[string]bool)
	}
	sha := protocol.ContentDigest(data)
	size := strconv.Itoa(len(data))
	if !b.captured[sha] {
		b.values = append(b.values, protocol.ArchiveBlob{SHA256: sha, Bytes: size, MediaType: media, Data: data})
		b.captured[sha] = true
	}
	return protocol.Content{Ref: sha, Purpose: protocol.ContentResult, SHA256: sha, Bytes: size, MediaType: media}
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
