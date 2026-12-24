import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
export const subagentsView = definePlugin({
  name: "flame.builtin.subagents-view",
  setup(ctx) {
    ctx.contributions.add(WORKSPACE_VIEW, {
      id: "subagents",
      title: "subagents.title",
      order: 80,
      target: "session",
      dock: { defaultPlacement: "dock", offer: "occasional", icon: "bot" },
      component: lazy(() =>
        import(/* @flame-lazy:workspace */ "@/features/chat/message/ui/SubagentsPanel").then(
          (m) => ({
            default: m.SubagentsPanel,
          }),
        ),
      ),
    });
  },
});
