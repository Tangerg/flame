package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	json "encoding/json/v2"
	"strings"
)

// A reference fixes the source, bytes and caller. The reader must still
// check current access and compare the content digest before returning it.
func (h *handler) referenceSignature(ctx context.Context, prefix string, encoded []byte) []byte {
	mac := hmac.New(sha256.New, h.actions[:])
	mac.Write([]byte(prefix + "\x00" + h.Store.StoreIdentity().Scope(ctx)))
	mac.Write(encoded)
	return mac.Sum(nil)
}
func (h *handler) signReference(ctx context.Context, prefix string, claim any) (string, error) {
	encoded, err := json.Marshal(claim, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(append(encoded, h.referenceSignature(ctx, prefix, encoded)...)), nil
}
func (h *handler) openReference(ctx context.Context, prefix, ref string, claim any) bool {
	token, ok := strings.CutPrefix(ref, prefix)
	if !ok || len(ref) > 4096 {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) <= sha256.Size {
		return false
	}
	encoded := raw[:len(raw)-sha256.Size]
	return hmac.Equal(h.referenceSignature(ctx, prefix, encoded), raw[len(encoded):]) && json.Unmarshal(encoded, claim, json.RejectUnknownMembers(true)) == nil
}
