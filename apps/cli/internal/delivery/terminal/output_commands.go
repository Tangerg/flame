package terminal

import (
	"context"
	"errors"
	"strings"
)

func (a *app) copyLastAssistant(sessionID string, notify func(string)) error {
	started := a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (string, error) {
			for reply, err := range a.runtime.RecentAssistantReplies(ctx, sessionID) {
				if err != nil {
					return "", err
				}
				if strings.TrimSpace(reply.Text) != "" {
					return reply.Text, nil
				}
			}
			return "", errors.New("the session has no assistant response to copy")
		},
		func(text string, err error) {
			if err != nil {
				notify("copy last response failed: " + err.Error())
				return
			}
			if err := a.loop.Clipboard().Copy(text); err != nil {
				notify("could not copy the last assistant response: " + err.Error())
				return
			}
			notify("copied the last assistant response")
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}
