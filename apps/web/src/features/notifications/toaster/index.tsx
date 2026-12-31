import { Toaster } from "@flame/ui";
import { useAgentNotificationLayer } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";

export function AppToaster() {
  const t = useT();
  const layer = useAgentNotificationLayer();
  // The chat publishes the available space around the composer and jump button on the layer.
  return (
    <Toaster
      container={layer}
      label={t("notifications.title")}
      dismissLabel={t("notifications.dismiss")}
    />
  );
}

export default definePlugin({
  name: "flame.builtin.toaster",
  setup(ctx) {
    contributeLayout(ctx.contributions, "app.overlay", {
      id: "toaster",
      order: 100,
      component: AppToaster,
    });
  },
});
