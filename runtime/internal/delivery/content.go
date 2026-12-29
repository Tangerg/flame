package delivery

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/frame/runtime/distribution"
	frame "github.com/Tangerg/frame/sdk/go"
)

const MaxRPCBodyBytes = 4 << 20
const stageMethod Name = "content.stage"

var (
	ErrInvalidContent   = errors.New("invalid content metadata or size")
	ErrDigestMismatch   = errors.New("content digest mismatch")
	ErrContentGone      = errors.New("content unavailable")
	ErrPurposeForbidden = errors.New("content purpose is not allowed")
)

var uploadBytes = map[protocol.ContentPurpose]int64{
	protocol.ContentRestore:    protocol.MaximumArchiveBytes,
	protocol.ContentPackage:    distribution.DefaultLimits().MaxArchiveBytes,
	protocol.ContentAttachment: 64 << 20,
}

func UploadLimit(purpose protocol.ContentPurpose) int64 { return uploadBytes[purpose] }

func uploadLimits() map[string]string {
	limits := make(map[string]string, len(uploadBytes))
	for purpose, size := range uploadBytes {
		limits[string(purpose)] = strconv.FormatInt(size, 10)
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
	if operation.GrantFrom(ctx) != nil {
		return decision, false, ErrPurposeForbidden
	}
	ctx, err = e.authorizeBrowser(ctx, stageMethod, nil)
	if err != nil {
		return decision, false, ErrPurposeForbidden
	}
	if upload.Scope != e.Scope(ctx) {
		return decision, false, protocol.ErrScopeMismatch
	}
	limit := UploadLimit(upload.Purpose)
	if limit == 0 {
		return decision, false, ErrPurposeForbidden
	}
	if validateLookupKey(upload.Key) != nil || requestID == "" || int64(len(upload.Data)) > limit {
		return decision, false, ErrInvalidContent
	}
	value, err := upload.Intent()
	if err != nil {
		return decision, false, ErrInvalidContent
	}
	if value.SHA256 != digest {
		return decision, false, ErrDigestMismatch
	}
	encoded, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		return decision, false, err
	}
	fingerprint := e.operationFingerprint(stageMethod, encoded)
	ctx = operation.Originate(operation.WithRequestID(ctx, requestID), stageMethod.String())
	key := operation.ScopedKey(ctx, upload.Key)
	releaseKey, err := e.idempotency.Serialize(ctx, key, protocol.CommandOptions{}.WaitBudget())
	if errors.Is(err, operation.ErrInProgress) {
		return decision, false, protocol.ErrCommandProcessing
	}
	if err != nil {
		return decision, false, err
	}
	defer releaseKey()
	created := false
	_, err = e.idempotency.InvokeAtomic(ctx, key, fingerprint, nil, func(completion *operation.AtomicCompletion) error {
		return completion.Commit(ctx, func(ctx context.Context) ([]byte, error) {
			now := time.Now().UTC().Truncate(time.Millisecond)
			value.Ref = rand.Text()
			value.ExpiresAt = now.Add(operation.StagingLifetime)
			if err := e.target.Store.PublishContent(ctx, operation.ContentOwner(ctx), operation.StagedContent{
				Ref: value.Ref, Purpose: string(value.Purpose), MediaType: value.MediaType, Name: value.Name, SHA256: value.SHA256,
				ExpiresAt: value.ExpiresAt, Data: upload.Data,
			}, now); err != nil {
				return nil, err
			}
			created = true
			return json.Marshal(value)
		})
	})
	switch {
	case errors.Is(err, frame.ErrConflict):
		return decision, false, e.commandFailure(ctx, key, toFailure(err))
	case errors.Is(err, operation.ErrInProgress):
		return decision, false, protocol.ErrCommandProcessing
	case err != nil:
		return decision, false, err
	}
	if created {
		e.target.Store.CommandsChanged()
	}
	record, err := e.idempotency.CommittedEvidence(ctx, key)
	if err != nil {
		return decision, false, err
	}
	decision, err = presentStaging(e.Scope(ctx), upload.Key, record)
	if err == nil && !created {
		if err := checkReceiptContent(ctx, e.target.Store, decision.Receipt.Refs); err != nil {
			return decision, false, protocol.WithRegistration(toFailure(err), true)
		}
	}
	return decision, created, err
}

func presentStaging(scope, key string, record operation.CommandEvidence) (protocol.ContentDecision, error) {
	var value protocol.Content
	if err := decodeStoredJSON(record.Payload, &value); err != nil {
		return protocol.ContentDecision{}, err
	}
	receipt := commandReceipt(scope, key, record)
	receipt.Refs = resultReferences(&value)
	return protocol.ContentDecision{State: protocol.DecisionDone, Value: value, Receipt: *receipt}, nil
}

func (e *Endpoint) ReadContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	ctx, release, err := e.admit(ctx)
	if err != nil {
		return operation.StagedContent{}, err
	}
	defer release()
	var name Name
	if strings.HasPrefix(ref, assetPrefix) {
		name = PluginsAsset
	}
	ctx, err = e.authorizeBrowser(ctx, name, nil)
	if err != nil {
		return operation.StagedContent{}, ErrContentGone
	}
	return e.target.readContent(ctx, ref)
}

func (h *handler) readContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	if b, ok := operation.ComponentFrom(ctx); ok && b.Effective.Scope == extension.ComponentScopeFile {
		content, err := readStagedContent(ctx, h.Store, ref)
		if err == nil && content.Purpose != string(protocol.ContentFile) {
			return operation.StagedContent{}, ErrContentGone
		}
		return content, err
	}
	if operation.GrantFrom(ctx) != nil {
		return readStagedContent(ctx, h.Store, ref)
	}
	if strings.HasPrefix(ref, assetPrefix) {
		return h.readAssetContent(ctx, ref)
	}
	if strings.HasPrefix(ref, exchangePrefix) {
		return h.readExchangeContent(ctx, ref)
	}
	if strings.HasPrefix(ref, itemContentPrefix) {
		return h.readItemContent(ctx, ref)
	}
	return readStagedContent(ctx, h.Store, ref)
}

// privatePurpose starts the purpose of stored content that no client may read by
// its reference.
const privatePurpose = "private."

func readStagedContent(ctx context.Context, store operation.ContentStore, ref string) (operation.StagedContent, error) {
	c, found, err := store.ReadContent(ctx, ref, time.Now())
	if err != nil {
		return c, err
	}
	if !found || strings.HasPrefix(c.Purpose, privatePurpose) {
		return c, ErrContentGone
	}
	return c, nil
}

func (h *handler) publishContent(ctx context.Context, purpose protocol.ContentPurpose, name, media string, data []byte) (protocol.Content, error) {
	return h.publishSessionContent(ctx, protocol.SessionKey{}, purpose, name, media, data)
}
func (h *handler) publishSessionContent(ctx context.Context, source protocol.SessionKey, purpose protocol.ContentPurpose, name, media string, data []byte) (protocol.Content, error) {
	return publishFor(ctx, h.Store, operation.ContentOwner(ctx), source, purpose, name, media, data, time.Now().UTC().Truncate(time.Millisecond).Add(operation.StagingLifetime))
}

func publishFor(ctx context.Context, store operation.ContentStore, owner string, source protocol.SessionKey, purpose protocol.ContentPurpose, name, media string, data []byte, expires time.Time) (protocol.Content, error) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	ref := protocol.Content{Ref: rand.Text(), Purpose: purpose, Name: name, MediaType: media, SHA256: protocol.ContentDigest(data), Bytes: strconv.Itoa(len(data)), ExpiresAt: expires}
	if err := store.PublishContent(ctx, owner, operation.StagedContent{SessionID: source.SessionID, HistoryID: source.HistoryID, Ref: ref.Ref, Purpose: string(purpose), Name: name, MediaType: media, SHA256: ref.SHA256, ExpiresAt: ref.ExpiresAt, Data: data}, now); err != nil {
		return protocol.Content{}, err
	}
	return ref, nil
}
