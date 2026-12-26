package tool

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"

	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
)

const modelNameDigestBytes = 8
const modelNameQualifier = "__"

var reservedModelSuffix = regexp.MustCompile(fmt.Sprintf(`%s[0-9a-f]{%d}$`, modelNameQualifier, hex.EncodedLen(modelNameDigestBytes)))

// Names gives every Tool of a catalog the name under which a model calls it. A
// name that several Tools claim is qualified for each of them. The names of the
// built-in Tools stay theirs, also in a Run that is not offered them.
func Names(catalog []Ref) map[Ref]string {
	names := make(map[Ref]string, len(catalog))
	claims := make(map[string]int, len(catalog))
	for _, ref := range catalog {
		if _, listed := names[ref]; !listed {
			names[ref] = ref.ModelName()
			claims[names[ref]]++
		}
	}
	for ref, name := range names {
		names[ref] = ref.PublishedName(claims[name] > 1 || builtincontract.Name(name).Valid() || reservedModelSuffix.MatchString(name))
	}
	return names
}

func (r Ref) PublishedName(qualified bool) string {
	if !qualified || r.kind != MCPKind {
		return r.ModelName()
	}
	return r.qualifiedModelName()
}

func (r Ref) qualifiedModelName() string {
	name := r.ModelName()
	digest := sha256.Sum256([]byte(r.String()))
	suffix := modelNameQualifier + hex.EncodeToString(digest[:modelNameDigestBytes])
	return name[:min(len(name), maximumModelNameBytes-len(suffix))] + suffix
}

func (r Ref) MatchesPublishedName(name string) bool {
	return name == r.ModelName() || r.kind == MCPKind && name == r.qualifiedModelName()
}
