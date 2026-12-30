package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Client) StageContent(ctx context.Context, upload protocol.Upload) (decision *protocol.ContentDecision, err error) {
	if c.runtime != nil {
		return nil, errors.New("runtime: direct content upload requires a host connection")
	}
	if upload.Scope == "" {
		return nil, protocol.ErrScopeMismatch
	}
	if err := protocol.ValidateIdempotencyKey(upload.Key); err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	intent, err := upload.Intent()
	if err != nil {
		return nil, err
	}
	if err := c.ensureScope(ctx); err != nil {
		return nil, err
	}
	call, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	var body io.ReadCloser
	dispatched := false
	defer func() {
		call.finish(body)
		if dispatched {
			err = commandDeliveryError(err)
		}
	}()
	request, err := http.NewRequestWithContext(call.ctx, http.MethodPost, c.endpoint+stageContentPath, bytes.NewReader(upload.Data))
	if err != nil {
		return nil, err
	}
	request.GetBody = nil
	request.Header.Set(headerSHA256, intent.SHA256)
	request.Header.Set(headerPurpose, string(upload.Purpose))
	request.Header.Set(headerIdempotencyKey, upload.Key)
	request.Header.Set(headerContentType, intent.MediaType)
	request.Header.Set(headerAccept, protocol.RPCDocumentMediaType)
	setOptionalHeader(request.Header, headerFilename, url.PathEscape(upload.Name))
	if err := c.authorize(request, upload.Scope); err != nil {
		return nil, err
	}
	dispatched = true
	response, err := c.send(request)
	if err != nil {
		return nil, call.readError(err)
	}
	body = response.Body
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
	if response.StatusCode != http.StatusCreated && response.StatusCode != http.StatusOK {
		return nil, call.readError(decodeTransportError(response, mediaType, c.maxMessageBytes))
	}
	if _, err := c.confirmResponse(request, response); err != nil {
		return nil, err
	}
	if mediaType != protocol.RPCDocumentMediaType {
		return nil, invalidRemote("invalid content receipt type")
	}
	data, err := readRemoteMessage(body, c.maxMessageBytes)
	if err != nil {
		return nil, call.readError(err)
	}
	result, err := decodeRemote[protocol.ContentDecision](data)
	if err != nil {
		return nil, err
	}
	if result.State != protocol.DecisionDone || result.Receipt.Key != upload.Key || result.Receipt.Method != "content.stage" ||
		result.Receipt.Scope != upload.Scope || !result.Value.MatchesUpload(intent) {
		return nil, invalidRemote("inconsistent content receipt")
	}
	return &result, nil
}

func (c *Client) ReadContent(ctx context.Context, content protocol.Content) ([]byte, error) {
	if c.runtime != nil {
		return nil, errors.New("runtime: direct content download requires a host connection")
	}
	ref := content.Ref
	if ref == "" || ref == "." || ref == ".." || url.PathEscape(ref) != ref {
		return nil, errors.New("runtime: invalid content reference")
	}
	if err := c.ensureScope(ctx); err != nil {
		return nil, err
	}
	call, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	var body io.ReadCloser
	defer func() { call.finish(body) }()
	request, err := http.NewRequestWithContext(call.ctx, http.MethodGet, c.endpoint+strings.Replace(readContentPath, "{ref}", ref, 1), nil)
	if err != nil {
		return nil, err
	}
	if err := c.authorize(request, ""); err != nil {
		return nil, err
	}
	response, err := c.send(request)
	if err != nil {
		return nil, call.readError(err)
	}
	body = response.Body
	if response.StatusCode != http.StatusOK {
		mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
		return nil, call.readError(decodeTransportError(response, mediaType, c.maxMessageBytes))
	}
	if _, err := c.confirmResponse(request, response); err != nil {
		return nil, err
	}
	size := response.ContentLength
	if size < 0 || size > protocol.MaximumContentBytes || !content.MatchesRepresentation(size, response.Header.Get(headerSHA256)) {
		return nil, invalidRemote("content headers differ from the reference")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(body, data); err != nil {
		return nil, call.readError(err)
	}
	if protocol.ContentDigest(data) != content.SHA256 {
		return nil, invalidRemote("content integrity check failed")
	}
	return data, nil
}
