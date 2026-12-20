package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Client) StageContent(ctx context.Context, upload protocol.Upload) (decision *protocol.ContentDecision, err error) {
	if r.runtime != nil {
		return nil, errors.New("runtime: direct content upload requires a host connection")
	}
	if upload.Scope == "" {
		return nil, protocol.ErrIdempotencyStoreMismatch
	}
	if err := protocol.ValidateIdempotencyKey(upload.Key); err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	if err := r.ensureScope(ctx); err != nil {
		return nil, err
	}
	call, err := r.begin(ctx)
	if err != nil {
		return nil, err
	}
	var body io.ReadCloser
	dispatched := false
	defer func() {
		call.finish(body)
		if dispatched && err != nil && !knownTransportRefusal(err) {
			err = errors.Join(ErrAcknowledgementUnknown, err)
		}
	}()
	request, err := http.NewRequestWithContext(call.ctx, http.MethodPost, r.endpoint+stageContentPath, bytes.NewReader(upload.Data))
	if err != nil {
		return nil, err
	}
	request.GetBody = nil
	digest := protocol.ContentDigest(upload.Data)
	request.Header.Set(headerSHA256, digest)
	request.Header.Set(headerPurpose, upload.Purpose)
	request.Header.Set(headerIdempotencyKey, upload.Key)
	request.Header.Set(headerContentType, upload.MediaType)
	request.Header.Set(headerAccept, protocol.RPCDocumentMediaType)
	setOptionalHeader(request.Header, headerFilename, url.PathEscape(upload.Name))
	if err := r.authorize(request, upload.Scope); err != nil {
		return nil, err
	}
	dispatched = true
	response, err := r.http.Do(request)
	if err != nil {
		return nil, call.readError(err)
	}
	body = response.Body
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
	if response.StatusCode != http.StatusCreated && response.StatusCode != http.StatusOK {
		return nil, call.readError(decodeTransportError(response, mediaType, r.maxMessageBytes))
	}
	if _, err := r.confirmResponse(request, response); err != nil {
		return nil, err
	}
	if mediaType != protocol.RPCDocumentMediaType {
		return nil, invalidRemote("invalid content receipt type")
	}
	data, err := readRemoteMessage(body, r.maxMessageBytes)
	if err != nil {
		return nil, call.readError(err)
	}
	result, err := decodeRemote[protocol.ContentDecision](data)
	if err != nil {
		return nil, err
	}
	if result.State != "done" || result.Receipt.Key != upload.Key || result.Receipt.Method != "content.stage" ||
		result.Receipt.Scope != upload.Scope || result.Value.Ref == "" || result.Value.SHA256 != digest ||
		result.Value.Purpose != upload.Purpose || result.Value.Name != upload.Name || result.Value.Bytes != strconv.Itoa(len(upload.Data)) {
		return nil, invalidRemote("inconsistent content receipt")
	}
	return &result, nil
}

func (r *Client) ReadContent(ctx context.Context, ref string) ([]byte, error) {
	if r.runtime != nil {
		return nil, errors.New("runtime: direct content download requires a host connection")
	}
	if ref == "" || ref == "." || ref == ".." || url.PathEscape(ref) != ref {
		return nil, errors.New("runtime: invalid content reference")
	}
	if err := r.ensureScope(ctx); err != nil {
		return nil, err
	}
	call, err := r.begin(ctx)
	if err != nil {
		return nil, err
	}
	var body io.ReadCloser
	defer func() { call.finish(body) }()
	request, err := http.NewRequestWithContext(call.ctx, http.MethodGet, r.endpoint+strings.Replace(readContentPath, "{ref}", ref, 1), nil)
	if err != nil {
		return nil, err
	}
	if err := r.authorize(request, ""); err != nil {
		return nil, err
	}
	response, err := r.http.Do(request)
	if err != nil {
		return nil, call.readError(err)
	}
	body = response.Body
	if response.StatusCode != http.StatusOK {
		mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
		return nil, call.readError(decodeTransportError(response, mediaType, r.maxMessageBytes))
	}
	if _, err := r.confirmResponse(request, response); err != nil {
		return nil, err
	}
	data, err := readRemoteMessage(body, r.maxMessageBytes)
	if err != nil {
		return nil, call.readError(err)
	}
	if response.Header.Get(headerSHA256) != protocol.ContentDigest(data) || response.ContentLength != int64(len(data)) {
		return nil, invalidRemote("content integrity check failed")
	}
	return data, nil
}
