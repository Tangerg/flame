package secret

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// DistributionRelease stands for whichever release the distribution supplies to
// an installation, so a product update keeps the grant.
const DistributionRelease = releasecatalog.Distribution

// An operator grants one recipient permission to use a value. There is no
// lookup by path or environment variable and no client-facing enumeration.
//
// A provider key is handed to installed code, so its grant names the Release it
// trusts. An MCP value goes to the endpoint or process alone. The connector
// that lists the server never sees it.
type Recipient struct {
	InstallationID    string   `json:"installationId"`
	Release           string   `json:"release,omitzero"`
	Provider          string   `json:"provider,omitzero"`
	ContributionID    string   `json:"contributionId,omitzero"`
	BaseURL           string   `json:"baseUrl,omitzero"`
	Server            string   `json:"server,omitzero"`
	URL               string   `json:"url,omitzero"`
	Header            string   `json:"header,omitzero"`
	ExecutableID      string   `json:"executableId,omitzero"`
	ExecutableVersion string   `json:"executableVersion,omitzero"`
	Args              []string `json:"args,omitzero"`
	WorkspaceID       string   `json:"workspaceId,omitzero"`
	Variable          string   `json:"variable,omitzero"`
}

func (r Recipient) valid() bool {
	if r.InstallationID == "" {
		return false
	}
	process := r.ExecutableID != "" || r.ExecutableVersion != "" || r.Variable != "" || len(r.Args) > 0 || r.WorkspaceID != ""
	http := r.URL != "" || r.Header != ""
	if r.Provider != "" {
		_, err := framevalue.ParseDigest(r.Release)
		return (err == nil || r.Release == DistributionRelease) && r.ContributionID != "" && r.Server == "" && !process && !http
	}
	if r.Server == "" || r.Release != "" || r.ContributionID != "" || r.BaseURL != "" || process == http {
		return false
	}
	if http {
		return r.URL != "" && r.Header != ""
	}
	return r.ExecutableID != "" && r.ExecutableVersion != "" && r.Variable != ""
}

func (r Recipient) matches(other Recipient) bool {
	return r.InstallationID == other.InstallationID && r.Release == other.Release &&
		r.Provider == other.Provider && r.ContributionID == other.ContributionID && r.BaseURL == other.BaseURL &&
		r.Server == other.Server && r.URL == other.URL && strings.EqualFold(r.Header, other.Header) &&
		r.ExecutableID == other.ExecutableID && r.ExecutableVersion == other.ExecutableVersion &&
		r.WorkspaceID == other.WorkspaceID && r.Variable == other.Variable && slices.Equal(r.Args, other.Args)
}

type Grant struct {
	ID        string    `json:"id"`
	Recipient Recipient `json:"recipient"`
	Value     string    `json:"value"`
}

func (g Grant) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte(Redacted)) }

type Registry struct{ grants map[string]*Grant }

func NewRegistry(entries []Grant) (Registry, error) {
	grants := make(map[string]*Grant, len(entries))
	for _, entry := range entries {
		if !identity.ValidDeclarationID(entry.ID) || entry.Value == "" || !entry.Recipient.valid() || grants[entry.ID] != nil {
			return Registry{}, errors.New("secret: invalid or duplicate managed grant")
		}
		entry.Recipient.Args = slices.Clone(entry.Recipient.Args)
		grants[entry.ID] = &entry
	}
	return Registry{grants: grants}, nil
}

type Value struct {
	literal string
	id      string
	grant   *Grant
}

func (v Value) Format(s fmt.State, _ rune)    { _, _ = s.Write([]byte(Redacted)) }
func (r Registry) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte(Redacted)) }

func Plain(value string) Value { return Value{literal: value} }

// Keep revoked references distinct from cleared slots. They can be inspected
// and replaced, but never inherit another credential.
func (r Registry) Reference(id string) Value { return Value{id: id, grant: r.grants[id]} }
func (v Value) ReferenceID() string          { return v.id }
func (v Value) Literal() string              { return v.literal }
func (v Value) Present() bool                { return v.id != "" || v.literal != "" }

func (v Value) Resolve(target Recipient) (string, bool) {
	if v.id == "" {
		return v.literal, true
	}
	if v.grant == nil || !v.grant.Recipient.matches(target) {
		return "", false
	}
	return v.grant.Value, true
}
