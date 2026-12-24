import { deferred } from "@/ui/deferred";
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
      component: deferred(() =>
        import(/* @flame-lazy:workspace */ "@/features/workspace/ui/files/FileWorkspace").then(
          (m) => m.FileWorkspace,
        ),
      ),
    });
  },
});
