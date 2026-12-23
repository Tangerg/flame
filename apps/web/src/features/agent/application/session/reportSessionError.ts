import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { t } from "@/lib/i18n/index";
import { describeRpcError } from "@/lib/rpcErrors";

type SessionMutation = "create" | "delete" | "fork" | "favorite" | "model";

export function reportSessionError(
  notifications: NotificationFeed,
  action: SessionMutation,
  error: unknown,
): void {
  console.error(`[session] ${action} failed:`, error);
  notifications.notify("error", t(`session.error.${action}`), {
    description: describeRpcError(error),
    source: "session",
  });
}
