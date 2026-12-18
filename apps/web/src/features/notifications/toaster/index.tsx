import { useLayoutEffect } from "react";
import { Toaster, useToastsPresent } from "@flame/ui";
import { useAgentNotificationLayer, useAgentShellElement } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";

export function AppToaster() {
  const t = useT();
  const shell = useAgentShellElement();
  const layer = useAgentNotificationLayer();
  const present = useToastsPresent();
  // The composer reserves reading space while notifications show; a page-level `:has()`
  // probe would restyle the whole document on every DOM insertion.
  useLayoutEffect(() => {
    if (!shell || !present) return;
    shell.setAttribute("data-toasts", "");
    return () => shell.removeAttribute("data-toasts");
  }, [shell, present]);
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
