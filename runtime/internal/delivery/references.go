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
func (s *Handler) referenceSignature(ctx context.Context, prefix string, encoded []byte) []byte {
	mac := hmac.New(sha256.New, s.views.actionKey[:])
	mac.Write([]byte(prefix + "\x00" + s.storeIdentity.Scope(ctx)))
	mac.Write(encoded)
	return mac.Sum(nil)
}
func (s *Handler) signReference(ctx context.Context, prefix string, claim any) (string, error) {
	encoded, err := json.Marshal(claim, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(append(encoded, s.referenceSignature(ctx, prefix, encoded)...)), nil
}
func (s *Handler) openReference(ctx context.Context, prefix, ref string, claim any) bool {
	token, ok := strings.CutPrefix(ref, prefix)
	if !ok || len(ref) > 4096 {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) <= sha256.Size {
		return false
	}
	encoded := raw[:len(raw)-sha256.Size]
	return hmac.Equal(s.referenceSignature(ctx, prefix, encoded), raw[len(encoded):]) && json.Unmarshal(encoded, claim, json.RejectUnknownMembers(true)) == nil
}
