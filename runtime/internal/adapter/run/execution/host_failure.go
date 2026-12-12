package execution

import "errors"

// A host fault has no authority to settle the Tool. Keep its diagnostic
// without exposing a nested operation's Failure or CallError to Scope.
func hostFailure(cause error) error {
	if cause == nil {
		return nil
	}
	return errors.New(cause.Error())
}
