package execution

// A host fault has no authority to settle the Tool. Keep its diagnostic
// without exposing a nested operation's Failure or CallError to Scope.
func hostFailure(cause error) error {
	if cause == nil {
		return nil
	}
	return &hostFault{cause: cause}
}

type hostFault struct{ cause error }

func (f *hostFault) Error() string { return f.cause.Error() }
func (f *hostFault) Cause() error  { return f.cause }
