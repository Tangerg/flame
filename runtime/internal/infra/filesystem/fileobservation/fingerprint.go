package fileobservation

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash"
	"os"
	"strconv"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type fingerprint [sha256.Size]byte

type fingerprintField string

const (
	fingerprintFieldLogicalPath  fingerprintField = "logical-path"
	fingerprintFieldPhysicalPath fingerprintField = "physical-path"
	fingerprintFieldState        fingerprintField = "state"
	fingerprintFieldPhysicalInfo fingerprintField = "physical-info"
	fingerprintFieldChildInfo    fingerprintField = "child-file-info"
	fingerprintFieldContent      fingerprintField = "content"
)

type fingerprintState string

const (
	fingerprintStateOutsideBoundary fingerprintState = "outside-boundary"
	fingerprintStateMissingTarget   fingerprintState = "missing-target"
	fingerprintStateTooLarge        fingerprintState = "too-large"
	fingerprintStateChanging        fingerprintState = "changing"
)

// Length framing keeps arbitrary path bytes distinct from field boundaries.
type fingerprintEncoder struct {
	digest hash.Hash
}

func newFingerprintEncoder() *fingerprintEncoder {
	return &fingerprintEncoder{digest: sha256.New()}
}

func (e *fingerprintEncoder) field(name fingerprintField, value string) {
	e.frame([]byte(name))
	e.frame([]byte(value))
}

func (e *fingerprintEncoder) state(value fingerprintState) {
	e.field(fingerprintFieldState, string(value))
}

func (e *fingerprintEncoder) fileInfo(scope fingerprintField, info os.FileInfo) {
	e.frame([]byte(scope))
	e.frame([]byte(strconv.FormatUint(uint64(info.Mode().Type()), 10)))
	e.frame([]byte(strconv.FormatInt(info.Size(), 10)))
	e.frame([]byte(strconv.FormatInt(info.ModTime().UnixNano(), 10)))
}

func (e *fingerprintEncoder) fileContent(target filesystem.Location, info os.FileInfo, maxBytes int64) (err error) {
	file, err := target.Expect(info).Open(maxBytes)
	if err != nil {
		return e.versionConflict(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	digest := sha256.New()
	if err := file.CopyTo(context.Background(), digest); err != nil {
		return e.versionConflict(err)
	}
	e.frame([]byte(fingerprintFieldContent))
	e.frame(digest.Sum(nil))
	return nil
}

// An edit during sampling signals a change without publishing a torn digest.
func (e *fingerprintEncoder) versionConflict(err error) error {
	if !changedDuringObservation(err) {
		return err
	}
	e.state(fingerprintStateChanging)
	return nil
}

func (e *fingerprintEncoder) sum() fingerprint {
	var value fingerprint
	copy(value[:], e.digest.Sum(nil))
	return value
}

func (e *fingerprintEncoder) frame(value []byte) {
	var prefix [binary.MaxVarintLen64]byte
	size := binary.PutUvarint(prefix[:], uint64(len(value)))
	_, _ = e.digest.Write(prefix[:size])
	_, _ = e.digest.Write(value)
}
