package runs

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

const MaximumIdentityBytes = 256

type executorIdentityValue struct {
	text string
}

func validateExecutionIdentity(kind, text string) error {
	if err := identity.ValidateURISafeASCII(text, MaximumIdentityBytes); err != nil {
		return fmt.Errorf("%s %w", kind, err)
	}
	return nil
}

func parseExecutionIdentity(kind, text string) (executorIdentityValue, error) {
	if err := validateExecutionIdentity(kind, text); err != nil {
		return executorIdentityValue{}, err
	}
	return executorIdentityValue{text: text}, nil
}

func requireConstructedExecutionIdentity(kind, text string) error {
	if text != "" {
		return nil
	}
	return validateExecutionIdentity(kind, text)
}

func ValidateExecutor(text string) error { return validateExecutionIdentity("executor identity", text) }

func ValidateInvocation(text string) error {
	return validateExecutionIdentity("invocation identity", text)
}

type InvocationID struct{ executorIdentityValue }

func ParseInvocation(text string) (InvocationID, error) {
	parsed, err := parseExecutionIdentity("invocation identity", text)
	return InvocationID{executorIdentityValue: parsed}, err
}

func (i InvocationID) String() string { return i.text }

func (i InvocationID) Validate() error {
	return requireConstructedExecutionIdentity("invocation identity", i.text)
}
