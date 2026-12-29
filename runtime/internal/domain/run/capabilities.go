package run

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type InsufficientCapabilitiesError struct {
	Missing Capabilities
}

func (i *InsufficientCapabilitiesError) Error() string {
	return fmt.Sprintf("run: caller capabilities are insufficient: requires %s", i.Missing)
}

type Capabilities struct {
	ChildRuns      bool            `json:"childRuns,omitzero"`
	InterruptTypes []InterruptType `json:"interruptTypes,omitempty"`
}

func (c Capabilities) Clone() Capabilities {
	c.InterruptTypes = slices.Clone(c.InterruptTypes)
	return c
}

func (c Capabilities) Validate() error {
	for index, interruptType := range c.InterruptTypes {
		if !interruptType.Valid() {
			return fmt.Errorf("run: capability interrupt type[%d] is unknown", index)
		}
		if index > 0 && c.InterruptTypes[index-1] >= interruptType {
			return errors.New("run: capability interrupt types must be sorted without duplicates")
		}
	}
	return nil
}

func (c Capabilities) Equal(other Capabilities) bool {
	left := c.Normalized()
	right := other.Normalized()
	return left.ChildRuns == right.ChildRuns && slices.Equal(left.InterruptTypes, right.InterruptTypes)
}

func (c Capabilities) Normalized() Capabilities {
	interruptTypes := slices.Clone(c.InterruptTypes)
	slices.Sort(interruptTypes)
	return Capabilities{
		ChildRuns:      c.ChildRuns,
		InterruptTypes: slices.Compact(interruptTypes),
	}
}

func (c Capabilities) IsEmpty() bool {
	return !c.ChildRuns && len(c.InterruptTypes) == 0
}

func (c Capabilities) MissingFrom(caller Capabilities) Capabilities {
	var missing Capabilities
	if c.ChildRuns && !caller.ChildRuns {
		missing.ChildRuns = true
	}
	for _, interruptType := range c.InterruptTypes {
		if !slices.Contains(caller.InterruptTypes, interruptType) {
			missing.InterruptTypes = append(missing.InterruptTypes, interruptType)
		}
	}
	return missing
}

func (c Capabilities) String() string {
	parts := make([]string, 0, 1+len(c.InterruptTypes))
	if c.ChildRuns {
		parts = append(parts, "child runs")
	}
	for _, interruptType := range c.InterruptTypes {
		parts = append(parts, string(interruptType)+" interrupts")
	}
	if len(parts) == 0 {
		return "no optional capabilities"
	}
	return strings.Join(parts, ", ")
}
