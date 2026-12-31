package identity

import (
	"strconv"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func DigestStrings(fields ...string) framevalue.Digest {
	h := framevalue.NewDigester()
	var prefix []byte
	for _, field := range fields {
		prefix = strconv.AppendInt(prefix[:0], int64(len(field)), 10)
		prefix = append(prefix, ':')
		_, _ = h.Write(prefix)
		_, _ = h.Write([]byte(field))
	}
	return h.Digest()
}

// OpeningKeyDigest matches the Start of a pending message to a published
// Run. Only the command receipt establishes admission.
func OpeningKeyDigest(key string) string {
	return framevalue.Hash([]byte("start:" + key)).String()
}
