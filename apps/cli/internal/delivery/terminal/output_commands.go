package terminal

import (
	"context"
)

type sessionOutputResult struct {
	sessionID string
	value     string
}

func (a *app) copyLastAssistant() error {
	sessionID := a.lifecycle.state.current.ID
	started := a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (sessionOutputResult, error) {
			snapshot, err := a.runtime.GetSession(ctx, sessionID)
			if err != nil {
				return sessionOutputResult{}, err
			}
			text, err := snapshot.LastAssistantText()
			if err != nil && snapshot.BeforeItems != "" {
				full, readErr := a.runtime.ReadSessionTranscript(ctx, sessionID)
				if readErr != nil {
					return sessionOutputResult{}, readErr
				}
				text, err = full.LastAssistantText()
			}
			return sessionOutputResult{sessionID: sessionID, value: text}, err
		},
		func(result sessionOutputResult, err error) {
			if err != nil {
				a.message("copy last response failed: " + err.Error())
				return
			}
			if a.lifecycle.state.current.ID != result.sessionID {
				a.message("copy canceled because the active session changed")
				return
			}
			if err := a.loop.Clipboard().Copy(result.value); err != nil {
				a.message("could not copy the last assistant response: " + err.Error())
				return
			}
			a.message("copied the last assistant response")
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}
