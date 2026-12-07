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

func (e *fingerprintEncoder) content(reader io.Reader, expectedSize int64) error {
	if expectedSize < 0 || expectedSize == math.MaxInt64 {
		return fmt.Errorf("invalid observed content size %d", expectedSize)
	}
	contentDigest := sha256.New()
	written, err := io.Copy(contentDigest, io.LimitReader(reader, expectedSize+1))
	if err != nil {
		return err
	}
	if written != expectedSize {
		return fmt.Errorf("observed content size changed: read %d bytes, expected %d", written, expectedSize)
	}
	e.frame([]byte(fingerprintFieldContent))
	e.frame(contentDigest.Sum(nil))
	return nil
}

func (e *fingerprintEncoder) fileContent(target observedName, info os.FileInfo, maxBytes int64) error {
	file, opened, err := target.openFile(info, maxBytes)
	if err != nil {
		return err
	}
	readErr := e.content(file, opened.Size())
	verifyErr := target.verifyFile(file, opened)
	return errors.Join(readErr, verifyErr, file.Close())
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
