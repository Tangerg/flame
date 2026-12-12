import { Toaster } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";

export function AppToaster() {
  const t = useT();
  return <Toaster label={t("notifications.title")} dismissLabel={t("notifications.dismiss")} />;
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
