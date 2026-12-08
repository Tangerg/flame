import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { ContextUsageGauge } from "@/features/chat/context-usage/ContextUsageGauge";
export default definePlugin({
  name: "flame.builtin.context-usage",
  setup(ctx) {
    contributeLayout(ctx.contributions, "composer.toolbar.start", {
      id: "context-usage",
      order: 10,
      component: ContextUsageGauge,
    });
  },
});
