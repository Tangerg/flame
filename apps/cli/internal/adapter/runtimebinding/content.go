package runtimebinding

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) stage(ctx context.Context, upload protocol.Upload) (*protocol.Content, error) {
	intent, err := upload.Intent()
	if err != nil {
		return nil, err
	}
	const method = "content.stage"
	staged, err := r.carryOut(ctx, journal.Write{Method: method, Action: intent}, r.delivery(func(ctx context.Context, options protocol.CommandOptions) (*protocol.Content, error) {
		upload.Scope, upload.Key = options.IdempotencyNamespace, options.IdempotencyKey
		decision, err := r.client.StageContent(ctx, upload)
		if err != nil {
			return nil, err
		}
		return &decision.Value, nil
	}, resultOf[protocol.Content](method)))
	if err != nil {
		return nil, err
	}
	if !staged.MatchesUpload(intent) {
		return nil, runtimeContractViolation("content does not match the original upload")
	}
	return staged, nil
}

func (r *Connection) CaptureAttachments(ctx context.Context, message authoring.Message, transfers retry.Mode) ([]protocol.InputBlock, error) {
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
			ref := &protocol.Content{Ref: attachment.DraftRef, Bytes: strconv.FormatInt(attachment.Size, 10), SHA256: attachment.Digest}
			data, err = transfers.Do(ctx, func(ctx context.Context) ([]byte, error) {
				return r.readContent(ctx, ref)
			})
		} else {
			data, err = localfile.Read(ctx, attachment.Path, authoring.MaxAttachmentBytes)
		}
		if err != nil {
			return nil, unattached(attachment, err)
		}
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		if attachment.Kind == protocol.InputAttachment && (!utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0) {
			return nil, unattached(attachment, errors.New("it is not valid text"))
		}
		upload := protocol.Upload{Purpose: protocol.ContentAttachment, Name: filepath.Base(attachment.Name), MediaType: attachment.MimeType, Data: data}
		staged, err := transfers.Do(ctx, func(ctx context.Context) (*protocol.Content, error) {
			return r.stage(ctx, upload)
		})
		if err != nil {
			return nil, unattached(attachment, err)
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

func unattached(file authoring.PlacedAttachment, err error) error {
	return fmt.Errorf("could not attach %s: %w", file.Name, err)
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
