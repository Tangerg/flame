package plugin

import (
	"errors"
	"slices"
	"unicode/utf8"
)

type OrderedComposition struct {
	reference string
	revision  string
	members   []ContributionSource
}

func NewOrderedComposition(reference, revision string, members []ContributionSource) (OrderedComposition, error) {
	if revision == "" || reference == "" || utf8.RuneCountInString(reference) > MaximumRoleCharacters || !utf8.ValidString(reference) {
		return OrderedComposition{}, ErrInvalid
	}
	seen := make(map[ContributionSource]bool, len(members))
	for _, member := range members {
		if err := member.Validate(); err != nil {
			return OrderedComposition{}, err
		}
		if member.Contract != reference || member.ContractDigest != members[0].ContractDigest {
			return OrderedComposition{}, errors.Join(ErrInvalid, errors.New("composition members require the same contract"))
		}
		if seen[member] {
			return OrderedComposition{}, errors.Join(ErrInvalid, errors.New("duplicate composition member"))
		}
		seen[member] = true
	}
	return OrderedComposition{reference: reference, revision: revision, members: slices.Clone(members)}, nil
}

func (c OrderedComposition) ContractReference() string     { return c.reference }
func (c OrderedComposition) Revision() string              { return c.revision }
func (c OrderedComposition) Members() []ContributionSource { return slices.Clone(c.members) }
