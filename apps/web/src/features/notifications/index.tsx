import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { NotificationsBadge } from "@/features/notifications/ui/NotificationsBadge";
import { READY_HANDLER } from "@/extensions/lifecycle";
import type { NotificationOwner } from "./adapters/notifications";
import { SYSTEM_NOTIFICATIONS_PLUGIN } from "@/features/notifications/application/systemNotificationRouting";

export const statusNotifications = definePlugin({
  name: "flame.builtin.status-notifications",
  setup(ctx) {
    contributeLayout(ctx.contributions, "sidebar.footer.status", {
      id: "notifications",
      order: 10,
      component: NotificationsBadge,
    });
  },
});

export function createSystemNotificationsPlugin(notifications: NotificationOwner) {
  return definePlugin({
    name: SYSTEM_NOTIFICATIONS_PLUGIN,
    setup(scope) {
      scope.lifetime.defer(notifications.dispose);
      scope.contributions.add(READY_HANDLER, () => notifications.start());
    },
  });
}
