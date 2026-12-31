import { useSyncExternalStore } from "react";
import { formatRelative, UpdateFeed, useNow, type FeedEntry, type StatusDotState } from "@flame/ui";
import { useLocale, useT } from "@/lib/i18n/index";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useSettingsPaneForIntent } from "@/features/settings/public/intent";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import type { NotificationLevel } from "@/features/notifications/public/types";

const LEVEL_STATE: Record<NotificationLevel, StatusDotState> = {
  error: "danger",
  warn: "warning",
  info: "idle",
};

export function NotificationsBadge() {
  const t = useT();
  const locale = useLocale();
  const workspace = useWorkspace();
  const settingsPane = useSettingsPaneForIntent("notifications");
  const { messages } = useNotifications();
  const log = useSyncExternalStore(messages.subscribe, messages.snapshot, messages.snapshot);
  const now = useNow("minute");
  const operations: FeedEntry[] = [];
  const notices: FeedEntry[] = [];
  for (const { id, read, level, message, timestamp, operation } of log.toReversed()) {
    const item = { id, read, title: message, state: LEVEL_STATE[level] };
    if (!operation) {
      notices.push({ ...item, time: formatRelative(locale, timestamp, now) });
      continue;
    }
    const { action, pending, detail, scope } = operation;
    const resultName = action && detail;
    operations.push({
      ...item,
      state: pending ? "running" : item.state,
      title: resultName || message,
      detail: resultName ? message : detail,
      action: action && {
        label: action.label,
        onOpen(origin) {
          if (!scope.aborted) action.open(origin);
        },
      },
    });
  }
  return (
    <UpdateFeed
      labels={{
        title: t("notifications.title"),
        trigger: (count) =>
          count ? t("status.notifications.unread", { count }) : t("status.notifications"),
        clear: t("notifications.clearAll"),
        markRead: t("notifications.markRead"),
        read: t("notifications.read"),
        empty: t("notifications.empty.title"),
      }}
      groups={[
        { id: "operations", title: t("notifications.operations"), entries: operations },
        { id: "notices", entries: notices },
      ]}
      settings={
        settingsPane === PLUGINS_PANE
          ? undefined
          : {
              label: t("notifications.settings"),
              onOpen: (origin) => openWorkspaceSettingsPane(workspace, settingsPane, origin),
            }
      }
      onRead={messages.markRead}
      onClear={messages.clearAll}
    />
  );
}
