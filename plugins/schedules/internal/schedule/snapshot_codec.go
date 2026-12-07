package schedule

import (
	json "encoding/json/v2"

	"github.com/Tangerg/frame/sdk/go/value"
)

type snapshotProjection Snapshot

func (Snapshot) JSONSchemaModel() any { return snapshotProjection{} }

func (s Snapshot) MarshalJSON() ([]byte, error) {
	return json.Marshal(snapshotProjection(s))
}

func (s *Snapshot) UnmarshalJSON(data []byte) error {
	var fields snapshotProjection
	if err := value.DecodeValue(data, &fields, "schedule snapshot"); err != nil {
		return err
	}
	state, err := Restore(Snapshot(fields))
	if err != nil {
		return err
	}
	*s = state.Snapshot()
	return nil
}
