package plugin

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/Tangerg/frame/sdk/go/value"
)

var (
	ErrUntrusted = errors.New("plugin: untrusted package source")
	ErrIsolation = errors.New("plugin: required isolation unavailable")
	ErrCatalog   = errors.New("plugin: package catalog unavailable")
	ErrPackage   = errors.New("plugin: invalid package")
)

type PackageSource struct {
	CatalogID string       `json:"catalogId,omitempty"`
	EntryID   string       `json:"entryId,omitempty"`
	Ref       string       `json:"ref,omitempty"`
	SHA256    value.Digest `json:"sha256"`
}

func (s PackageSource) Validate() error {
	if s.SHA256.IsZero() || (s.Ref == "" && (s.CatalogID == "" || s.EntryID == "")) || (s.Ref != "" && (s.CatalogID != "" || s.EntryID != "")) {
		return fmt.Errorf("%w: incomplete or mixed package identity", ErrInvalid)
	}
	for _, id := range []string{s.CatalogID, s.EntryID, s.Ref} {
		if !utf8.ValidString(id) || len(id) > MaximumCommandTextCharacters {
			return fmt.Errorf("%w: invalid package identity", ErrInvalid)
		}
	}
	return nil
}
