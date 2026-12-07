import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
export const fileView = definePlugin({
  name: "flame.builtin.view-file",
  setup(ctx) {
    ctx.contributions.add(WORKSPACE_VIEW, {
      id: "file",
      title: "workspace.view.title.filePreview",
      order: 20,
      dock: { defaultPlacement: "dock" },
      component: lazy(() =>
        import(/* @flame-lazy:workspace */ "@/features/workspace/ui/files/FileWorkspace").then(
          (m) => ({
            default: m.FileWorkspace,
          }),
        ),
      ),
    });
  },
});
