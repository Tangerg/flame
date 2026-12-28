package protocol

import (
	"bytes"
	"fmt"
)

// DecodeRequest retains the original command for validation and replay even if the caller reuses its buffer.
func DecodeRequest(encoded []byte, target any) (WireMembers, error) {
	members, err := decodeWire(bytes.Clone(encoded), target)
	if err != nil {
		return WireMembers{}, fmt.Errorf("%w: %w", ErrInvalidParams, err)
	}
	return members, nil
}
