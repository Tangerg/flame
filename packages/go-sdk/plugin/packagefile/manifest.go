package packagefile

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const ManifestName = "plugin.json"
const ManifestSchema = "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json"

var namePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)

func ValidName(name string) bool {
	return len(name) <= 64 && namePattern.MatchString(name) && !strings.Contains(name, "--") && !strings.Contains(name, "..")
}

type Manifest struct {
	Name          string
	Version       string
	Description   string
	Extensions    jsontext.Value
	UnknownFields []string
}

func ParseManifest(body []byte) (Manifest, error) {
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(body, &fields); err != nil {
		return Manifest{}, fmt.Errorf("manifest object: %w", err)
	}
	if fields == nil {
		return Manifest{}, errors.New("manifest must be a JSON object")
	}
	var manifest Manifest
	var schema, metadata string
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		raw := fields[name]
		var err error
		switch name {
		case "$schema":
			err = readText(raw, &schema)
		case "name":
			err = readText(raw, &manifest.Name)
		case "version":
			err = readText(raw, &manifest.Version)
		case "description":
			err = readText(raw, &manifest.Description)
		case "homepage", "repository", "license":
			err = readText(raw, &metadata)
		case "keywords":
			err = validateKeywords(raw)
		case "author":
			err = validateAuthor(raw)
		case "extensions":
			manifest.Extensions = raw
		default:
			manifest.UnknownFields = append(manifest.UnknownFields, name)
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest field %q: %w", name, err)
		}
	}
	if schema != ManifestSchema {
		return Manifest{}, fmt.Errorf("unsupported manifest schema %q", schema)
	}
	if !ValidName(manifest.Name) {
		return Manifest{}, fmt.Errorf("invalid package name %q", manifest.Name)
	}
	return manifest, nil
}

func validateKeywords(raw jsontext.Value) error {
	var keywords []string
	if err := framevalue.DecodeValue(raw, &keywords, "plugin declaration"); err != nil {
		return fmt.Errorf("manifest keywords: %w", err)
	}
	if keywords == nil {
		return errors.New("invalid keywords")
	}
	return nil
}

func validateAuthor(raw jsontext.Value) error {
	var author map[string]jsontext.Value
	if err := json.Unmarshal(raw, &author); err != nil {
		return fmt.Errorf("manifest author: %w", err)
	}
	if author == nil {
		return errors.New("invalid author")
	}
	for field, value := range author {
		switch field {
		case "name", "email", "url":
			var text string
			if err := readText(value, &text); err != nil {
				return fmt.Errorf("author field %q: %w", field, err)
			}
		default:
			return fmt.Errorf("invalid author field %q", field)
		}
	}
	return nil
}

func readText(raw jsontext.Value, target *string) error {
	if raw.Kind() != '"' {
		return errors.New("expected text")
	}
	return json.Unmarshal(raw, target)
}
