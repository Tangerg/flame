package protocol

// StreamError ends an observation after acknowledgement. It never settles a
// command. The original receipt and key still govern recovery.
type StreamError struct {
	Failure   FailureData `json:"failure"`
	Reconnect bool        `json:"reconnect"`
	cause     Failure
}

func (e *StreamError) Error() string { return e.Failure.Message }
func (e *StreamError) Unwrap() error { return e.cause }

func NewStreamError(failure Failure, requestID string, subscription bool) *StreamError {
	data := failure.Problem()
	data.RequestID = requestID
	data.Recorded = nil
	return &StreamError{Failure: data, Reconnect: subscription && data.Recovery == RecoverWait, cause: failure}
}

func DecodeStreamError(params []byte) (*StreamError, error) {
	var terminal StreamError
	if err := DecodeResponse(params, &terminal); err != nil {
		return nil, err
	}
	if terminal.Failure.Recorded != nil {
		return nil, ErrInvalidResponse
	}
	cause, err := decodedFailure(terminal.Failure)
	if err != nil {
		return nil, err
	}
	terminal.cause = cause
	return &terminal, nil
}
