package keybinding

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/oolong/ui/core/input"
)

type Binding struct {
	Action    settings.Action
	Sequences []input.Keys
}

func Parse(actions map[settings.Action][]string) ([]Binding, error) {
	bindings := make([]Binding, 0, len(actions))
	owners := make(map[string]settings.Action)
	for _, action := range slices.Sorted(maps.Keys(actions)) {
		binding := Binding{Action: action}
		for _, encoded := range actions[action] {
			sequence, ok := input.ParseKeys(encoded)
			if !ok {
				return nil, settings.Unusable("keys."+string(action), fmt.Sprintf("has %q, which is not a key", encoded))
			}
			identity := sequence.String()
			if owner, exists := owners[identity]; exists && owner != action {
				return nil, settings.Problem{
					Settings: []string{"keys." + string(owner), "keys." + string(action)},
					Reason:   "both have " + identity,
				}
			}
			owners[identity] = action
			binding.Sequences = append(binding.Sequences, sequence)
		}
		bindings = append(bindings, binding)
	}
	return bindings, nil
}
