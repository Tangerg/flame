package runoutcome

import "slices"

type Kind string

const (
	Completed Kind = "completed"
	TimedOut  Kind = "timedOut"
	Failed    Kind = "failed"

	Canceled Kind = "canceled"
	Lost     Kind = "lost"
)

func UnsuccessfulValues() []string {
	return []string{string(TimedOut), string(Failed), string(Canceled), string(Lost)}
}

func (Kind) Values() []string           { return append([]string{string(Completed)}, UnsuccessfulValues()...) }
func (k Kind) JSONSchemaEnum() []string { return k.Values() }
func (k Kind) Unsuccessful() bool       { return slices.Contains(UnsuccessfulValues(), string(k)) }
func (k Kind) Valid() bool              { return k == Completed || k.Unsuccessful() }
