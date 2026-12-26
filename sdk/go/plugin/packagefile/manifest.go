package packagefile

import (
	"encoding/json/jsontext"
	"fmt"
	"reflect"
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

// Manifest is the plugin.json of the Agent Plugins standard.
type Manifest struct {
	Schema      string   `json:"$schema"`
	Name        string   `json:"name"`
	Version     string   `json:"version,omitzero"`
	Description string   `json:"description,omitzero"`
	Homepage    string   `json:"homepage,omitzero"`
	Repository  string   `json:"repository,omitzero"`
	License     string   `json:"license,omitzero"`
	Keywords    []string `json:"keywords,omitzero"`
	Author      *Author  `json:"author,omitzero"`
	// Extensions go by the namespace that defines them.
	Extensions map[string]jsontext.Value `json:"extensions,omitzero"`

	// UnknownFields are not in the standard, which has a client report them and
	// go on without them.
	UnknownFields []string `json:"-"`
}

type Author struct {
	Name  string `json:"name,omitzero"`
	Email string `json:"email,omitzero"`
	URL   string `json:"url,omitzero"`
}

func ParseManifest(body []byte) (Manifest, error) {
	var members map[string]jsontext.Value
	if err := framevalue.DecodeValue(body, &members, ManifestName); err != nil {
		return Manifest{}, err
	}
	fields := framevalue.Fields(reflect.TypeFor[Manifest]())
	var unknown []string
	for name := range members {
		if !slices.ContainsFunc(fields, func(field framevalue.Field) bool { return field.Name == name }) {
			unknown = append(unknown, name)
			delete(members, name)
		}
	}
	slices.Sort(unknown)
	defined, err := framevalue.EncodeJSON(members)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := framevalue.DecodeValue(defined.Bytes(), &manifest, ManifestName); err != nil {
		return Manifest{}, err
	}
	if manifest.Schema != ManifestSchema {
		return Manifest{}, fmt.Errorf("%s: unsupported manifest schema %q", ManifestName, manifest.Schema)
	}
	if !ValidName(manifest.Name) {
		return Manifest{}, fmt.Errorf("%s: invalid package name %q", ManifestName, manifest.Name)
	}
	manifest.UnknownFields = unknown
	return manifest, nil
}
