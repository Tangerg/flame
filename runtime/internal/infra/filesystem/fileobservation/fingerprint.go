package fileobservation

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"os"
	"strconv"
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

func (e *fingerprintEncoder) fileContent(target observedName, info os.FileInfo, maxBytes int64) (err error) {
	file, opened, err := target.openFile(info, maxBytes)
	if err != nil {
		return e.versionConflict(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	size := opened.Size()
	if size < 0 || size == math.MaxInt64 {
		return fmt.Errorf("invalid observed content size %d", size)
	}
	digest := sha256.New()
	n, err := io.Copy(digest, io.LimitReader(file, size+1))
	if err != nil {
		return err
	}
	if err := target.verifyFile(file, opened); err != nil {
		return e.versionConflict(err)
	}
	if n != size {
		return fmt.Errorf("observed content size differs: read %d bytes, expected %d", n, size)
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
