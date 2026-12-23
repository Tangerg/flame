package plugin

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// BindingChoice records consent to a contribution and its contract. Only the
// installation selects a release. Executions capture a ContributionSource.
type BindingChoice struct {
	Installation   identity.InstallationID `json:"installation"`
	Contribution   ContributionID          `json:"contribution"`
	ContractDigest framevalue.Digest       `json:"contractDigest"`
}

func (c BindingChoice) Validate() error {
	return errors.Join(c.Installation.Validate(), c.Contribution.Validate(), c.ContractDigest.Validate())
}

func (c BindingChoice) Matches(snapshot Snapshot, declaration Contribution) bool {
	return c.Installation == snapshot.Installation.ID() && c.Contribution == declaration.ID && c.ContractDigest == declaration.Contract.Digest()
}

type Availability string

const (
	Unselected   Availability = "unselected"
	Missing      Availability = "missing"
	Incompatible Availability = "incompatible"
	Disabled     Availability = "disabled"
	Available    Availability = "available"
)

func (c BindingChoice) Resolve(snapshot Snapshot) (Contribution, Availability) {
	if c == (BindingChoice{}) {
		return Contribution{}, Unselected
	}
	declaration, found := snapshot.Selected.Contribution(c.Contribution)
	if !found || snapshot.Installation.ID() != c.Installation {
		return Contribution{}, Missing
	}
	if !c.Matches(snapshot, declaration) {
		return Contribution{}, Incompatible
	}
	if !snapshot.Installation.ServerEnabled(declaration.Server) {
		return Contribution{}, Disabled
	}
	return declaration, Available
}

type ProviderSelection struct{ record SelectionRecord }

type SelectionRecord struct {
	Role     string
	Revision string
	Choice   BindingChoice
}

func NewProviderSelection(record SelectionRecord) (ProviderSelection, error) {
	if record.Role == "" || utf8.RuneCountInString(record.Role) > MaximumRoleCharacters || !utf8.ValidString(record.Role) || strings.ContainsAny(record.Role, " \t\r\n") {
		return ProviderSelection{}, fmt.Errorf("%w: provider role reference", ErrInvalid)
	}
	if record.Revision == "" {
		return ProviderSelection{}, ErrInvalid
	}
	if record.Selected() {
		if err := record.Choice.Validate(); err != nil {
			return ProviderSelection{}, err
		}
	}
	return ProviderSelection{record: record}, nil
}

func (s ProviderSelection) Snapshot() SelectionRecord { return s.record }

func (s ProviderSelection) Validate() error {
	_, err := NewProviderSelection(s.record)
	return err
}

func (r SelectionRecord) Selected() bool { return r.Choice != (BindingChoice{}) }

func (r SelectionRecord) Matches(snapshot Snapshot, declaration Contribution) bool {
	return r.Choice.Matches(snapshot, declaration) && slices.Contains(declaration.SelectionRoles(), r.Role)
}

func (r SelectionRecord) Resolve(snapshot Snapshot) (Contribution, Availability) {
	declaration, status := r.Choice.Resolve(snapshot)
	if status == Available && !slices.Contains(declaration.SelectionRoles(), r.Role) {
		return Contribution{}, Incompatible
	}
	return declaration, status
}
