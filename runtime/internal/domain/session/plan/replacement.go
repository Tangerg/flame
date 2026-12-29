package plan

type Replacement struct {
	expected Version
	state    State
}

func NewReplacement(expected Version, state State) (Replacement, error) {
	replacement := Replacement{expected: expected, state: state}
	if err := replacement.Validate(); err != nil {
		return Replacement{}, err
	}
	return replacement, nil
}

func (r Replacement) ExpectedVersion() Version { return r.expected }

func (r Replacement) State() State { return r.state }

func (r Replacement) Validate() error {
	return r.expected.AdvancesTo(r.state)
}
