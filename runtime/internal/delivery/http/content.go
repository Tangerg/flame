package http

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/go-chi/chi/v5"
)

func (s *Server) stageContent(w http.ResponseWriter, r *http.Request) {
	if r = acceptHeaders(w, r, s.endpoint, false); r == nil {
		return
	}
	if !acceptsDelivery(r.Header.Get("Accept"), false) {
		writeProblem(w, protocol.ErrDeliveryMismatch, "expected a JSON reply")
		return
	}
	if operation.GrantFrom(r.Context()) != nil {
		writeProblem(w, protocol.ErrPurposeForbidden, "workspace reader cannot stage content")
		return
	}
	purpose := protocol.ContentPurpose(r.Header.Get(headerPurpose))
	limit := delivery.UploadLimit(purpose)
	if limit == 0 {
		writeProblem(w, protocol.ErrPurposeForbidden, "invalid upload purpose")
		return
	}
	name, err := url.PathUnescape(r.Header.Get(headerFilename))
	if err != nil || r.ContentLength < 0 || r.Header.Get(headerSHA256) == "" || r.Header.Get(headerContentType) == "" || r.Header.Get(headerIdempotencyKey) == "" {
		writeProblem(w, protocol.ErrContentInvalid, "invalid or missing upload headers")
		return
	}
	if r.ContentLength > limit {
		writeProblem(w, protocol.ErrTooLarge, "upload exceeds limit")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, r.ContentLength+1))
	if err != nil || int64(len(data)) != r.ContentLength {
		writeProblem(w, protocol.ErrContentInvalid, "incomplete upload")
		return
	}
	decision, created, err := s.endpoint.StageContent(r.Context(), protocol.Upload{
		Scope: r.Header.Get(headerScope), Key: r.Header.Get(headerIdempotencyKey), Purpose: purpose, Name: name, MediaType: r.Header.Get(headerContentType), Data: data,
	}, w.Header().Get(headerRequestID), r.Header.Get(headerSHA256))
	switch {
	case errors.Is(err, delivery.ErrPurposeForbidden):
		writeProblem(w, protocol.ErrPurposeForbidden, "caller is not authorized for this upload")
	case errors.Is(err, protocol.ErrScopeMismatch):
		writeProblem(w, protocol.ErrScopeMismatch, "the scope changed")
	case errors.Is(err, delivery.ErrDigestMismatch):
		writeProblem(w, protocol.ErrDigestMismatch, "incorrect content digest")
	case errors.Is(err, delivery.ErrInvalidContent):
		writeProblem(w, protocol.ErrContentInvalid, "invalid content metadata")
	case errors.Is(err, protocol.ErrContentGone):
		writeProblem(w, err, "original upload is unavailable")
	case errors.Is(err, protocol.ErrCommandProcessing):
		writeProblem(w, protocol.ErrCommandProcessing, "original upload is processing")
	case errors.Is(err, operation.ErrStagingFull):
		writeProblem(w, protocol.ErrQuotaExceeded, "staging capacity exhausted")
	case errors.Is(err, protocol.ErrCommandRetired):
		writeProblem(w, err, "the command key has been retired")
	case errors.Is(err, protocol.ErrKeyConflict):
		writeProblem(w, err, "key already used for another command")
	case err != nil:
		recordError(r.Context(), "content.stage", err)
		writeProblem(w, protocol.ErrInternal, "upload could not be confirmed")
	default:
		w.Header().Set(headerContentType, jsonUTF8MediaType)
		if created {
			w.WriteHeader(http.StatusCreated)
		}
		if err := json.MarshalWrite(w, decision); err != nil {
			recordError(r.Context(), "content.receipt", err)
		}
	}
}

func (s *Server) readContent(w http.ResponseWriter, r *http.Request) {
	if r = acceptHeaders(w, r, s.endpoint, false); r == nil {
		return
	}
	content, err := s.endpoint.ReadContent(r.Context(), chi.URLParam(r, "ref"))
	if errors.Is(err, delivery.ErrContentGone) {
		writeProblem(w, protocol.ErrContentGone, "content is unavailable")
		return
	}
	if err != nil {
		recordError(r.Context(), "content.read", err)
		writeProblem(w, protocol.ErrInternal, "content could not be read")
		return
	}
	etag := strconv.Quote(content.Ref)
	w.Header().Set("ETag", etag)
	for candidate := range strings.SplitSeq(r.Header.Get("If-None-Match"), ",") {
		match := strings.TrimSpace(candidate)
		if match == "*" || strings.TrimPrefix(match, "W/") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	data := content.Data
	status := http.StatusOK
	byteRange, validator := r.Header.Get("Range"), r.Header.Get("If-Range")
	if byteRange != "" && (validator == "" || validator == etag) {
		start, end, valid := singleRange(byteRange, len(data))
		if !valid {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(data)))
			writeProblem(w, protocol.ErrRangeInvalid, "expected a single satisfiable byte range")
			return
		}
		status = http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		data = data[start : end+1]
	}
	filename := content.Name
	if filename == "" {
		filename = content.Ref
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set(headerSHA256, content.SHA256)
	w.Header().Set(headerContentType, content.MediaType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		recordError(r.Context(), "content.write", err)
	}
}

func singleRange(value string, size int) (int, int, bool) {
	span, ok := strings.CutPrefix(value, "bytes=")
	first, last, hasDash := strings.Cut(span, "-")
	if !ok || !hasDash || size == 0 {
		return 0, 0, false
	}
	if first == "" {
		length, err := strconv.ParseUint(last, 10, 63)
		if err != nil || length == 0 {
			return 0, 0, false
		}
		return size - int(min(length, uint64(size))), size - 1, true
	}
	start, err := strconv.ParseUint(first, 10, 63)
	if err != nil || start >= uint64(size) {
		return 0, 0, false
	}
	if last == "" {
		return int(start), size - 1, true
	}
	end, err := strconv.ParseUint(last, 10, 63)
	if err != nil || start > end {
		return 0, 0, false
	}
	return int(start), int(min(end, uint64(size-1))), true
}
