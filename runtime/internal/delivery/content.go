package delivery

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"mime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const MaxRPCBodyBytes = 4 << 20
const stageMethod Name = "content.stage"

var (
	ErrInvalidContent   = errors.New("invalid content metadata or size")
	ErrDigestMismatch   = errors.New("content digest mismatch")
	ErrContentGone      = errors.New("content unavailable")
	ErrPurposeForbidden = errors.New("content purpose is not allowed")
)

func UploadLimit(purpose string) int64 {
	switch purpose {
	case "restore":
		return protocol.MaximumSessionArtifactBytes
	case "attachment", "package":
		return 64 << 20
	default:
		return 0
	}
}

func uploadLimits() map[string]string {
	limits := make(map[string]string)
	for _, purpose := range []string{"attachment", "restore", "package"} {
		limits[purpose] = strconv.FormatInt(UploadLimit(purpose), 10)
	}
	return limits
}

func (e *Endpoint) StageContent(ctx context.Context, upload protocol.Upload, requestID, digest string) (protocol.ContentDecision, bool, error) {
	var decision protocol.ContentDecision
	ctx, release, err := e.admit(ctx)
	if err != nil {
		return decision, false, err
	}
	defer release()
	if upload.Scope != e.StoreNamespace() {
		return decision, false, protocol.ErrIdempotencyStoreMismatch
	}
	limit := UploadLimit(upload.Purpose)
	if limit == 0 {
		return decision, false, ErrPurposeForbidden
	}
	name := upload.Name
	media, params, err := mime.ParseMediaType(upload.MediaType)
	if err != nil || !strings.Contains(media, "/") || strings.Contains(media, "*") ||
		!validLookupKey(upload.Key) || requestID == "" ||
		int64(len(upload.Data)) > limit || !utf8.ValidString(name) || len(name) > 255 ||
		strings.ContainsAny(name, `/\:`) || name == "." || name == ".." || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return decision, false, ErrInvalidContent
	}
	if protocol.ContentDigest(upload.Data) != digest {
		return decision, false, ErrDigestMismatch
	}
	value := protocol.Content{Purpose: upload.Purpose, MediaType: mime.FormatMediaType(media, params), Name: name, SHA256: digest, Bytes: strconv.Itoa(len(upload.Data))}
	fingerprint, err := operationFingerprint(stageMethod, value)
	if err != nil {
		return decision, false, err
	}
	ctx = operation.Originate(operation.WithRequestID(ctx, requestID), stageMethod.String())
	created := false
	_, err = e.idempotency.InvokeAtomic(ctx, upload.Key, fingerprint, nil, func(completion *operation.AtomicCompletion) error {
		return completion.Commit(ctx, func(tx context.Context) ([]byte, error) {
			now := time.Now().UTC().Truncate(time.Millisecond)
			value.Ref = rand.Text()
			value.ExpiresAt = now.Add(operation.StagingLifetime)
			if err := e.store.PublishContent(tx, operation.StagedContent{
				Ref: value.Ref, Purpose: value.Purpose, MediaType: value.MediaType, Name: name, SHA256: value.SHA256,
				ExpiresAt: value.ExpiresAt, Data: upload.Data,
			}, now); err != nil {
				return nil, err
			}
			created = true
			return json.Marshal(value)
		})
	})
	if err != nil {
		return decision, false, err
	}
	if created {
		e.store.CommandsChanged()
	}
	record, err := e.idempotency.CommittedEvidence(ctx, upload.Key)
	if err != nil {
		return decision, false, err
	}
	decision, err = presentStaging(e.StoreNamespace(), upload.Key, record)
	return decision, created, err
}

func presentStaging(scope, key string, record operation.CommandEvidence) (protocol.ContentDecision, error) {
	var value protocol.Content
	if err := decodeStoredJSON(record.Payload, &value); err != nil {
		return protocol.ContentDecision{}, err
	}
	receipt := commandReceipt(scope, key, record)
	receipt.Refs = []protocol.Ref{{Type: "Content", ID: value.Ref}}
	return protocol.ContentDecision{State: "done", Value: value, Receipt: *receipt}, nil
}

func (e *Endpoint) ReadContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	ctx, release, err := e.admit(ctx)
	if err != nil {
		return operation.StagedContent{}, err
	}
	defer release()
	if strings.HasPrefix(ref, itemContentPrefix) {
		reader, ok := e.target.(interface {
			readItemContent(context.Context, string) (operation.StagedContent, error)
		})
		if !ok {
			return operation.StagedContent{}, ErrContentGone
		}
		return reader.readItemContent(ctx, ref)
	}
	return readStagedContent(ctx, e.store, ref)
}

func (s *Handler) readContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	if strings.HasPrefix(ref, itemContentPrefix) {
		return s.readItemContent(ctx, ref)
	}
	return readStagedContent(ctx, s.content, ref)
}

func readStagedContent(ctx context.Context, store operation.ContentStore, ref string) (operation.StagedContent, error) {
	c, found, err := store.ReadContent(ctx, ref, time.Now())
	if err != nil {
		return c, err
	}
	if !found {
		return c, ErrContentGone
	}
	return c, nil
}
