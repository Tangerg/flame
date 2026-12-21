package runtimebinding

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type fileTooLargeError struct {
	maximumBytes int64
}

func (a fileTooLargeError) Error() string {
	return fmt.Sprintf("file exceeds %d bytes", a.maximumBytes)
}

func readUploadFile(ctx context.Context, path string, maximumBytes int64) (_ []byte, err error) {
	if causeErr := context.Cause(ctx); causeErr != nil {
		return nil, causeErr
	}
	source, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if err := validateUploadFile(source, maximumBytes); err != nil {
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
			return nil, fileTooLargeError{maximumBytes: maximumBytes}
		default:
			return nil, err
		}
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()
	if err := validateUploadFile(opened, maximumBytes); err != nil {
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
		return nil, fileTooLargeError{maximumBytes: maximumBytes}
	}
	if err := filesystem.VerifyPathVersion(file, opened, path); err != nil {
		if errors.Is(err, filesystem.ErrChanged) {
			return nil, errors.New("file changed while it was being read")
		}
		return nil, fmt.Errorf("verify file after reading: %w", err)
	}
	return data, nil
}

func validateUploadFile(info os.FileInfo, maximumBytes int64) error {
	if !info.Mode().IsRegular() {
		return errors.New("file is not a regular file")
	}
	if info.Size() > maximumBytes {
		return fileTooLargeError{maximumBytes: maximumBytes}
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

func (r *Connection) stage(ctx context.Context, upload protocol.Upload) (*protocol.Content, error) {
	intent, err := upload.Intent()
	if err != nil {
		return nil, err
	}
	staged, err := r.write(ctx, workbench.Write{Method: "content.stage", Request: intent}, func(options protocol.CommandOptions) (*protocol.Content, error) {
		upload.Scope = options.IdempotencyNamespace
		upload.Key = options.IdempotencyKey
		receipt, err := r.client.StageContent(ctx, upload)
		if err != nil {
			return nil, err
		}
		return &receipt.Value, nil
	})
	if err != nil {
		return nil, err
	}
	if !staged.MatchesUpload(intent) {
		return nil, runtimeContractViolation("content does not match the original upload")
	}
	return staged, nil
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
		var data []byte
		var err error
		if attachment.DraftRef != "" {
			data, err = r.readContent(ctx, &protocol.Content{Ref: attachment.DraftRef, Bytes: strconv.FormatInt(attachment.Size, 10), SHA256: attachment.Digest})
		} else {
			data, err = readUploadFile(ctx, attachment.Path, authoring.MaxAttachmentBytes)
		}
		if err != nil {
			return nil, fmt.Errorf("read attachment %q: %w", attachment.Name, err)
		}
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		if attachment.Kind == protocol.InputAttachment && (!utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0) {
			return nil, fmt.Errorf("read attachment %q: content is not valid text", attachment.Name)
		}
		staged, err := r.stage(ctx, protocol.Upload{Purpose: protocol.ContentAttachment, Name: filepath.Base(attachment.Name), MediaType: attachment.MimeType, Data: data})
		if err != nil {
			return nil, fmt.Errorf("upload attachment %q: %w", attachment.Name, classifyError(err))
		}
		block := protocol.InputBlock{Kind: attachment.Kind, Ref: staged.Ref, SHA256: staged.SHA256}
		if attachment.Kind == protocol.InputImage {
			block.Alt = attachment.Name
		}
		blocks = append(blocks, block)
	}
	if err := r.requireInputCapabilities(blocks); err != nil {
		return nil, err
	}
	return blocks, nil
}

func (r *Connection) requireInputCapabilities(input []protocol.InputBlock) error {
	for _, block := range input {
		if block.Kind == protocol.InputImage {
			return r.requireFeature(protocol.FeatureMultimodal)
		}
	}
	return nil
}

func (r *Connection) readContent(ctx context.Context, content *protocol.Content) ([]byte, error) {
	if content == nil || content.Ref == "" {
		return nil, runtimeContractViolation("missing content reference")
	}
	data, err := r.client.ReadContent(ctx, content.Ref)
	if err != nil {
		return nil, classifyError(err)
	}
	if protocol.ContentDigest(data) != content.SHA256 || strconv.Itoa(len(data)) != content.Bytes {
		return nil, runtimeContractViolation("content does not match its reference")
	}
	return data, nil
}
