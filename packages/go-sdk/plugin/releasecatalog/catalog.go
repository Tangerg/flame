package releasecatalog

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
	"github.com/Tangerg/frame/sdk/go/value"
	"golang.org/x/mod/semver"
)

const maxIndexBytes = 1 << 20

type Entry struct {
	Package       string       `json:"package"`
	Version       string       `json:"version"`
	Description   string       `json:"description,omitempty"`
	OS            string       `json:"os,omitempty"`
	Arch          string       `json:"arch,omitempty"`
	Digest        value.Digest `json:"digest"`
	ArchiveURL    string       `json:"archiveUrl"`
	ArchiveSHA256 value.Digest `json:"archiveSha256"`
}

type Index struct {
	entries []Entry
}

func (c Client) Read(ctx context.Context, source string) (Index, error) {
	endpoint, err := catalogEndpoint(source)
	if err != nil {
		return Index{}, err
	}
	origin := endpoint.Origin()
	body, err := c.open(ctx, endpoint, &origin)
	if err != nil {
		return Index{}, fmt.Errorf("fetch release catalog: %w", err)
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxIndexBytes+1))
	if err != nil {
		return Index{}, fmt.Errorf("read release catalog: %w", err)
	}
	if len(data) > maxIndexBytes {
		return Index{}, errors.New("release catalog exceeds its size limit")
	}
	var document struct {
		Releases []Entry `json:"releases"`
	}
	if err := json.Unmarshal(data, &document, json.RejectUnknownMembers(true)); err != nil {
		return Index{}, fmt.Errorf("decode release catalog: %w", err)
	}
	if document.Releases == nil {
		return Index{}, errors.New("release catalog requires a releases array")
	}
	for i, entry := range document.Releases {
		if err := entry.Validate(); err != nil {
			return Index{}, fmt.Errorf("release catalog entry %d: %w", i+1, err)
		}
	}
	slices.SortFunc(document.Releases, compareEntries)
	for i := 1; i < len(document.Releases); i++ {
		previous, current := document.Releases[i-1], document.Releases[i]
		if previous.Package == current.Package && previous.Version == current.Version &&
			(previous.OS == "" || previous.OS == current.OS && previous.Arch == current.Arch) {
			return Index{}, fmt.Errorf("ambiguous release catalog target for %s %s", current.Package, current.Version)
		}
	}
	return Index{entries: document.Releases}, nil
}

func (e Entry) Validate() error {
	if !packagefile.ValidName(e.Package) || semver.Canonical("v"+e.Version) != "v"+e.Version {
		return errors.New("invalid package name or release version")
	}
	if (e.OS != "" || e.Arch != "") && (!packagefile.ValidName(e.OS) || !packagefile.ValidName(e.Arch)) {
		return errors.New("expected both operating system and architecture")
	}
	if e.Digest.IsZero() || e.ArchiveSHA256.IsZero() {
		return errors.New("release digest and archive checksum are required")
	}
	_, err := httpsEndpoint(e.ArchiveURL)
	return err
}

func compareEntries(a, b Entry) int {
	if a.Package != b.Package {
		return cmp.Compare(a.Package, b.Package)
	}
	if a.Version != b.Version {
		return semver.Compare("v"+b.Version, "v"+a.Version)
	}
	if a.OS != b.OS {
		return cmp.Compare(a.OS, b.OS)
	}
	return cmp.Compare(a.Arch, b.Arch)
}

func (i Index) Search(query string) []Entry {
	query = strings.ToLower(strings.TrimSpace(query))
	result := make([]Entry, 0)
	for _, entry := range i.entries {
		if strings.Contains(entry.Package, query) ||
			strings.Contains(strings.ToLower(entry.Description), query) {
			result = append(result, entry)
		}
	}
	return result
}

func Stable(version string) bool {
	v := "v" + version
	return semver.Canonical(v) == v && semver.Prerelease(v) == ""
}

func (i Index) Newer(name, version, os, arch string) (Entry, bool) {
	current := "v" + version
	for _, entry := range i.entries {
		next := "v" + entry.Version
		if entry.Package == name && (entry.OS == "" || entry.OS == os && entry.Arch == arch) &&
			semver.Major(next) == semver.Major(current) && Stable(entry.Version) &&
			semver.Compare(next, current) > 0 {
			return entry, true
		}
	}
	return Entry{}, false
}
