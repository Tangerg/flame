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

// A remote sender supplies a digest to verify across the transfer. An
// in-process caller has only the original bytes.
func (e *Endpoint) StageContent(ctx context.Context, upload protocol.Upload, requestID string, sentDigest *string) (protocol.ContentDecision, bool, error) {
	var decision protocol.ContentDecision
	ctx, release, err := e.admit(ctx)
	if err != nil {
		return decision, false, err
	}
	defer release()
	if operation.GrantFrom(ctx) != nil {
		return decision, false, protocol.ErrPurposeForbidden
	}
	ctx, err = e.authorizeBrowser(ctx, stageMethod, nil)
	if err != nil {
		return decision, false, protocol.ErrPurposeForbidden
	}
	if upload.Scope != e.Scope(ctx) {
		return decision, false, protocol.ErrScopeMismatch
	}
	limit := UploadLimit(upload.Purpose)
	if limit == 0 {
		return decision, false, protocol.ErrPurposeForbidden
	}
	if requestID == "" {
		return decision, false, protocol.ErrContentInvalid
	}
	if int64(len(upload.Data)) > limit {
		return decision, false, protocol.ErrTooLarge
	}
	if err := validateLookupKey(upload.Key); err != nil {
		return decision, false, err
	}
	value, err := upload.Intent()
	if err != nil {
		return decision, false, err
	}
	if sentDigest != nil && value.SHA256 != *sentDigest {
		return decision, false, protocol.ErrDigestMismatch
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
			scope := operation.ContentScope{Principal: operation.ContentOwner(ctx)}
			if err := e.target.Store.PublishContent(ctx, scope, now, stagedFile(value, upload.Data)); err != nil {
				return nil, err
			}
			created = true
			return json.Marshal(value)
		})
	})
	switch {
	case errors.Is(err, operation.ErrStagingFull):
		return decision, false, protocol.ErrQuotaExceeded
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
		return operation.StagedContent{}, protocol.ErrContentGone
	}
	return e.target.readContent(ctx, ref)
}

func (h *handler) readContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	if b, ok := operation.ComponentFrom(ctx); ok && b.Effective.Scope == extension.ComponentScopeFile {
		return readStagedContent(ctx, h.Store, ref, protocol.ContentFile)
	}
	if operation.GrantFrom(ctx) != nil {
		return readStagedContent(ctx, h.Store, ref, "")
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
	return readStagedContent(ctx, h.Store, ref, "")
}

// privatePurpose starts the purpose of stored content that no client may read by
// its reference.
const privatePurpose = "private."

func readStagedContent(ctx context.Context, store operation.ContentStore, ref string, only protocol.ContentPurpose) (operation.StagedContent, error) {
	c, found, err := store.ReadContent(ctx, ref, time.Now())
	if err != nil {
		return operation.StagedContent{}, err
	}
	if !found || strings.HasPrefix(c.Purpose, privatePurpose) {
		return operation.StagedContent{}, protocol.ErrContentGone
	}
	if only != "" && c.Purpose != string(only) {
		return operation.StagedContent{}, protocol.ErrContentGone
	}
	if err := verifyStagedContent(c); err != nil {
		return operation.StagedContent{}, err
	}
	return c, nil
}

// Check the bytes only after the caller has established access to the reference.
func verifyStagedContent(c operation.StagedContent) error {
	if protocol.ContentDigest(c.Data) != c.SHA256 {
		return runtimeProduced("invalid content", errors.New("stored bytes differ from their digest"))
	}
	return nil
}

func decodePrivateJSON(c operation.StagedContent, target any) error {
	if err := verifyStagedContent(c); err != nil {
		return err
	}
	return decodeStoredJSON(c.Data, target)
}

func stagedFile(file protocol.Content, data []byte) operation.StagedContent {
	return operation.StagedContent{Ref: file.Ref, Purpose: string(file.Purpose), MediaType: file.MediaType, Name: file.Name,
		SHA256: file.SHA256, ExpiresAt: file.ExpiresAt, Data: data}
}

func privateJSON(ref, purpose string, data []byte, expires time.Time) operation.StagedContent {
	return operation.StagedContent{Ref: ref, Purpose: purpose, MediaType: "application/json",
		SHA256: protocol.ContentDigest(data), ExpiresAt: expires, Data: data}
}

type stagedFiles struct {
	expires time.Time
	parts   []operation.StagedContent
}

func (files *stagedFiles) add(purpose protocol.ContentPurpose, name, media string, data []byte) protocol.Content {
	file := protocol.Content{Ref: rand.Text(), Purpose: purpose, Name: name, MediaType: media,
		SHA256: protocol.ContentDigest(data), Bytes: strconv.Itoa(len(data)), ExpiresAt: files.expires}
	files.parts = append(files.parts, stagedFile(file, data))
	return file
}

func (h *handler) publishContent(ctx context.Context, source protocol.SessionKey, purpose protocol.ContentPurpose, name, media string, data []byte) (protocol.Content, error) {
	scope := operation.ContentScope{Principal: operation.ContentOwner(ctx), SessionID: source.SessionID, HistoryID: source.HistoryID}
	return publishFor(ctx, h.Store, scope, purpose, name, media, data)
}

func publishFor(ctx context.Context, store operation.ContentStore, scope operation.ContentScope, purpose protocol.ContentPurpose, name, media string, data []byte) (protocol.Content, error) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	files := stagedFiles{expires: now.Add(operation.StagingLifetime)}
	ref := files.add(purpose, name, media, data)
	if err := store.PublishContent(ctx, scope, now, files.parts...); err != nil {
		return protocol.Content{}, err
	}
	return ref, nil
}
