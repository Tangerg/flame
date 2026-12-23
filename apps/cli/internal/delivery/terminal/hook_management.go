package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
)

type hookScreens struct {
	screenHost
	service Hooks
}

func (h *hookScreens) PrepareHookTrust(trusted bool) error {
	workspaceID := h.session.current.Workspace.ID
	h.status.notify("loading repository hook trust")
	if !h.tasks.session(hookOperation,
		func(ctx context.Context) (workspace.RepositoryHookTrust, error) {
			return h.service.RepositoryTrust(ctx, workspaceID)
		},
		func(current workspace.RepositoryHookTrust, err error) {
			if err != nil {
				h.message("load repository hooks failed: " + err.Error())
				return
			}
			if current.RepositoryRoot == "" {
				h.message("this workspace has no repository root to trust")
				return
			}
			if current.Trusted == trusted {
				state := "revoked"
				if trusted {
					state = "trusted"
				}
				h.message("repository hooks are already " + state + format.Separator + current.RepositoryRoot)
				return
			}
			title, question, action := "Revoke repository hooks", "Disable repository hooks from "+current.RepositoryRoot+"?", "Revoke trust"
			if trusted {
				title, question, action = "Trust repository hooks", "Allow reviewed repository hooks from "+current.RepositoryRoot+" to execute?", "Trust hooks"
			}
			h.confirm(title, question, action, "", func() { h.setHookTrust(current, trusted) })
		},
	) {
		return hookOperation.busy()
	}
	return nil
}

func (h *hookScreens) setHookTrust(current workspace.RepositoryHookTrust, trusted bool) {
	h.status.notify("updating repository hook trust")
	if !h.tasks.admissionMutation(hookOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, h.service.SetRepositoryTrust(ctx, current, trusted)
		},
		func(_ struct{}, err error) {
			if err != nil {
				h.message("update repository hook trust failed: " + err.Error())
				return
			}
			h.status.notify("repository hook trust updated")
		},
	) {
		h.message(hookOperation.busy().Error())
	}
}
