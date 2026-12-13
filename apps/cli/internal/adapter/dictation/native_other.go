//go:build !darwin || !cgo

package dictation

const nativeAvailable = false

func RunHelper() int { return 1 }
