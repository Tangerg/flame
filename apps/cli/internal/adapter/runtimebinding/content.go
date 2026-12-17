package runtimebinding

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type attachmentTooLargeError struct {
	maximumBytes int64
}

func (a attachmentTooLargeError) Error() string {
	return fmt.Sprintf("file exceeds %d bytes", a.maximumBytes)
}

func loadAttachmentFile(ctx context.Context, path string, maximumBytes int64) (_ []byte, err error) {
	if causeErr := context.Cause(ctx); causeErr != nil {
		return nil, causeErr
	}
	source, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if err := validateAttachmentSource(source, maximumBytes); err != nil {
		return nil, err
	}
	file, opened, err := filesystem.OpenFileExpected(path, source, maximumBytes)
	if err != nil {
		switch {
		case errors.Is(err, filesystem.ErrChanged):
			return nil, errors.New("file changed while it was being opened")
		case errors.Is(err, filesystem.ErrNotRegular):
			return nil, errors.New("file is not a regular file")
		case errors.Is(err, filesystem.ErrFileTooLarge):
			return nil, attachmentTooLargeError{maximumBytes: maximumBytes}
		default:
			return nil, err
		}
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()
	if err := validateAttachmentSource(opened, maximumBytes); err != nil {
		return nil, err
	}

	data, err := io.ReadAll(io.LimitReader(contextReader{Context: ctx, Reader: file}, maximumBytes+1))
	if err != nil {
		return nil, err
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if int64(len(data)) > maximumBytes {
		return nil, attachmentTooLargeError{maximumBytes: maximumBytes}
	}
	if err := filesystem.VerifyPathVersion(file, opened, path); err != nil {
		if errors.Is(err, filesystem.ErrChanged) {
			return nil, errors.New("file changed while it was being read")
		}
		return nil, fmt.Errorf("verify file after reading: %w", err)
	}
	return data, nil
}

func validateAttachmentSource(info os.FileInfo, maximumBytes int64) error {
	if !info.Mode().IsRegular() {
		return errors.New("file is not a regular file")
	}
	if info.Size() > maximumBytes {
		return attachmentTooLargeError{maximumBytes: maximumBytes}
	}
	return nil
}

type contextReader struct {
	context.Context
	io.Reader
}

func (c contextReader) Read(buffer []byte) (int, error) {
	if err := context.Cause(c.Context); err != nil {
		return 0, err
	}
	return c.Reader.Read(buffer)
}

const (
	textAttachmentStart = "--- attached file: "
	textAttachmentEnd   = "\n--- end attached file ---"
)

// CLI text attachments are separate text blocks on the wire. Once the
// transcript joins the blocks, a pasted delimiter is indistinguishable from
// a file boundary. Reuse only prose from the original input blocks.
func userPromptText(input []protocol.InputBlock) string {
	var parts []string
	for _, block := range input {
		if block.Type != protocol.ContentBlockText {
			continue
		}
		if strings.HasPrefix(block.Text, textAttachmentStart) && strings.HasSuffix(block.Text, textAttachmentEnd) {
			continue
		}
		parts = append(parts, block.Text)
	}
	return strings.Join(parts, "\n\n")
}

func (r *Connection) CaptureAttachments(ctx context.Context, message authoring.Message) ([]protocol.InputBlock, error) {
	if err := message.ValidateForSend(); err != nil {
		return nil, err
	}
	blocks := make([]protocol.InputBlock, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		data, err := loadAttachmentFile(ctx, attachment.Path, authoring.MaxAttachmentBytes)
		if err != nil {
			return nil, fmt.Errorf("read attachment %q: %w", attachment.Name, err)
		}
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		switch attachment.Kind {
		case protocol.ContentBlockText:
			if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
				return nil, fmt.Errorf("read attachment %q: content is not valid text", attachment.Name)
			}
			blocks = append(blocks, protocol.InputBlock{
				Type: protocol.ContentBlockText,
				Text: fmt.Sprintf(textAttachmentStart+"%q ---\n%s"+textAttachmentEnd, attachment.Name, data),
			})
		case protocol.ContentBlockImage:
			blocks = append(blocks, protocol.InputBlock{
				Type: protocol.ContentBlockImage, Mime: attachment.MimeType,
				Data: base64.StdEncoding.EncodeToString(data),
			})
		default:
			return nil, fmt.Errorf("attachment %q has unsupported kind %q", attachment.Name, attachment.Kind)
		}
	}
	if err := r.requireInputCapabilities(blocks); err != nil {
		return nil, err
	}
	return blocks, nil
}

func (r *Connection) requireInputCapabilities(input []protocol.InputBlock) error {
	for _, block := range input {
		if block.Type == protocol.ContentBlockImage {
			return r.requireFeature(protocol.FeatureMultimodal)
		}
	}
	return nil
}
