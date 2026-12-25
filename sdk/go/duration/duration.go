// Package duration describes whole time units representable by time.Duration.
package duration

import (
	"math"
	"time"

	"github.com/Tangerg/scope/jsonschema"
)

const (
	MaxMilliseconds = math.MaxInt64 / int64(time.Millisecond)
	MaxSeconds      = math.MaxInt64 / int64(time.Second)
)

type PositiveMilliseconds int64

func (ms PositiveMilliseconds) Valid() bool { return ms > 0 && int64(ms) <= MaxMilliseconds }

func (PositiveMilliseconds) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Minimum: new(1.0), Maximum: new(float64(MaxMilliseconds))}
}

// Duration returns zero when the optional limit is absent.
func (ms *PositiveMilliseconds) Duration() time.Duration {
	if ms == nil {
		return 0
	}
	return time.Duration(*ms) * time.Millisecond
}

type PositiveSeconds int64

func (PositiveSeconds) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Minimum: new(1.0), Maximum: new(float64(MaxSeconds))}
}

func (s PositiveSeconds) Duration() time.Duration { return time.Duration(s) * time.Second }
