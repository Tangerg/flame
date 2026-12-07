import { definePlugin } from "@/extensions/definePlugin";
import { WORKSPACE, type WorkspaceService } from "@/features/workspace/public/workspaceService";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { type WorkspaceOwner } from "@/features/workspace/adapters/workspace";
export function createWorkspaceService(owner: WorkspaceOwner) {
  const { navigation } = owner.access;
  const workspace: WorkspaceService = {
    openView(id) {
      if (!lookupExtensionByKey(WORKSPACE_VIEW, id)) {
        console.warn(`[plugin] workspace.openView("${id}"): no view registered`);
        return;
      }
      navigation.openView(id);
    },
    closeView(id) {
      navigation.closeView(id);
      navigation.closeDockView(id);
    },
  };

  return definePlugin({
    name: "flame.builtin.workspace-service",
    provides: { workspace: WORKSPACE },
    setup: () => ({ workspace }),
  });
}
