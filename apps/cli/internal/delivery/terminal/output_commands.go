package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (a *app) copyLastAssistant(key protocol.SessionKey, to control.Notices) error {
	const action = "copy the last reply"
	started := a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (string, error) {
			for reply, err := range a.runtime.RecentAssistantReplies(ctx, key) {
				if err != nil {
					return "", err
				}
				if strings.TrimSpace(reply.Text) != "" {
					return reply.Text, nil
				}
			}
			return "", errors.New("the session has none")
		},
		func(text string, err error) {
			if err != nil {
				warnFailed(to, action, err)
				return
			}
			if err := a.loop.Clipboard().Copy(text); err != nil {
				warnFailed(to, action, err)
				return
			}
			to.Tell("copied the last reply")
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}
