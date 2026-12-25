package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
)

type hookScreens struct {
	screenHost
	service Hooks
}

func (h *hookScreens) PrepareHookTrust(trusted bool) error {
	workspaceID := h.session.current.Workspace.ID
	if !h.tasks.announcing(h, "reading the trust in the repository's hooks").session(hookOperation,
		func(ctx context.Context) (workspace.RepositoryHookTrust, error) {
			return h.service.RepositoryTrust(ctx, workspaceID)
		},
		func(current workspace.RepositoryHookTrust, err error) {
			if err != nil {
				warnFailed(h, "read the trust in the repository's hooks", err)
				return
			}
			if current.RepositoryRoot == "" {
				h.tell("this workspace is not in a repository")
				return
			}
			if current.Trusted == trusted {
				h.tell("the hooks of " + current.RepositoryRoot + " are already " + hookTrust(trusted))
				return
			}
			question, action := "Disable the hooks of this repository?", "Revoke trust"
			if trusted {
				question, action = "Allow the reviewed hooks of this repository to run?", "Trust hooks"
			}
			h.confirm(question, action, current.RepositoryRoot, func() { h.setHookTrust(current, trusted) })
		},
	) {
		return hookOperation.busy()
	}
	return nil
}

func hookTrust(trusted bool) string {
	if trusted {
		return "trusted"
	}
	return "not trusted"
}

func (h *hookScreens) setHookTrust(current workspace.RepositoryHookTrust, trusted bool) {
	if !h.tasks.announcing(h, "changing the trust in the repository's hooks").admissionMutation(hookOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, h.service.SetRepositoryTrust(ctx, current, trusted)
		},
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(h, "change the trust in the repository's hooks", err)
				return
			}
			h.tell("the hooks of this repository are now " + hookTrust(trusted))
		},
	) {
		h.warn(hookOperation.busy().Error())
	}
}
