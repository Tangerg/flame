package identity

import (
	"io"
	"strconv"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func DigestStrings(fields ...string) framevalue.Digest {
	h := framevalue.NewDigester()
	for _, field := range fields {
		_, _ = io.WriteString(h, strconv.Itoa(len(field))+":"+field)
	}
	return h.Digest()
}

// OpeningKeyDigest matches the Start of a pending message to a published
// Run. Only the command receipt establishes admission.
func OpeningKeyDigest(key string) string {
	return framevalue.Hash([]byte("start:" + key)).String()
}
