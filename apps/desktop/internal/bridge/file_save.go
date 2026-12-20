package bridge

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaximumExportChunkBytes = 1 << 20

func ValidateFileName(suggestedFilename string) error {
	if !utf8.ValidString(suggestedFilename) {
		return errors.New("filename is not valid UTF-8")
	}
	if suggestedFilename == "" || suggestedFilename == "." || suggestedFilename == ".." {
		return errors.New("filename must name a file")
	}
	if strings.ContainsAny(suggestedFilename, `/\:`) {
		return errors.New("filename must be a basename")
	}
	if strings.IndexFunc(suggestedFilename, unicode.IsControl) >= 0 {
		return errors.New("filename contains control characters")
	}
	return nil
}

var errChunkTooLarge = Reject(ChunkTooLarge, errors.New("chunk exceeds native export capacity"))

func DecodeExportChunk(contentBase64 string) ([]byte, error) {
	if len(contentBase64) > base64.StdEncoding.EncodedLen(MaximumExportChunkBytes) {
		return nil, errChunkTooLarge
	}
	contents, err := base64.StdEncoding.Strict().DecodeString(contentBase64)
	if err != nil || len(contents) == 0 || strings.ContainsAny(contentBase64, "\r\n") {
		return nil, Reject(InvalidArgs, errors.New("contents must be nonempty canonical base64"))
	}
	if len(contents) > MaximumExportChunkBytes {
		return nil, errChunkTooLarge
	}
	return contents, nil
}
