//go:build !darwin

package sandbox

import "fmt"

func checkBackend() error {
	return fmt.Errorf("%w: supported backend requires macOS Seatbelt", ErrUnavailable)
}

func (Confiner) command(string, string, []string) (Command, error) {
	return Command{}, checkBackend()
}
