package transcript

import "errors"

var (
	ErrRunNotFound = errors.New("run not found in timeline")
	ErrNotRoot     = errors.New("run is not a root run")
)

type Position string

const (
	Beginning Position = "beginning"
	Before    Position = "before"
	Through   Position = "through"
	Latest    Position = "latest"
)
