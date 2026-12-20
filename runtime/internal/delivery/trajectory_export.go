package delivery

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type archiveBlobs struct {
	captured map[string]bool
	values   []protocol.ArchiveBlob
}

func (b *archiveBlobs) capture(ctx context.Context, s *Handler, ref *protocol.Content) error {
	if ref == nil {
		return nil
	}
	if !b.captured[ref.SHA256] {
		data, err := s.readContent(ctx, ref.Ref)
		if err != nil {
			return err
		}
		if saved := b.add(data.Data, ref.MediaType); saved.SHA256 != ref.SHA256 || saved.Bytes != ref.Bytes {
			return errors.New("archive: content changed during capture")
		}
	}
	ref.Ref = ref.SHA256
	ref.ExpiresAt = time.Time{}
	return nil
}

func (b *archiveBlobs) reference(_ context.Context, _ protocol.SessionKey, _ string, part int, data []byte, media, name string) (*protocol.Content, error) {
	ref := b.add(data, media)
	ref.Name = name
	if part >= 0 {
		ref.Purpose = "attachment"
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
	return protocol.Content{Ref: sha, Purpose: "result", SHA256: sha, Bytes: size, MediaType: media}
}

type encodedSizeLimit struct {
	remaining int
	data      bytes.Buffer
}

func (w *encodedSizeLimit) Write(value []byte) (int, error) {
	if len(value) > w.remaining {
		return 0, sessions.ErrExportTooLarge
	}
	w.remaining -= len(value)
	return w.data.Write(value)
}
