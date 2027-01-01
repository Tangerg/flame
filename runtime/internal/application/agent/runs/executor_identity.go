package runs

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

const maximumIdentityBytes = 256

func validateExecutionIdentity(kind, text string) error {
	if err := identity.ValidateURISafeASCII(text, maximumIdentityBytes); err != nil {
		return fmt.Errorf("%s %w", kind, err)
	}
	return nil
}

func validateExecutor(text string) error { return validateExecutionIdentity("executor identity", text) }

func validateInvocation(text string) error {
	return validateExecutionIdentity("invocation identity", text)
}
