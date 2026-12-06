import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useSyncExternalStore } from "react";
import { Popover } from "@/ui/index";
import { SectionLabel } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { IconButton, Metadata, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { formatRelative } from "@/lib/i18n/relativeTime";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useSettingsPaneForIntent } from "@/features/settings/public/intent";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import {
  type NotificationEntry,
  type NotificationLevel,
} from "@/features/notifications/public/types";
import {
  notificationBadgeText,
  unreadNotificationCount,
} from "@/features/notifications/application/notificationsReadout";
const dotTone: Record<NotificationLevel, "err" | "waiting" | "idle"> = {
  error: "err",
  warn: "waiting",
  info: "idle",
};

const styles = stylex.create({
  panel: {
    width: `min(360px, calc(100dvw - ${space.s4}))`,
    maxHeight: "min(480px, var(--available-height))",
    display: "flex",
    flexDirection: "column",
  },
  header: { paddingInline: space.s3, paddingBlock: space.s2, flexShrink: 0 },
  list: {
    overflowY: "auto",
    overscrollBehavior: "contain",
    minHeight: 0,
    listStyle: "none",
    margin: 0,
    padding: 0,
  },
  empty: { paddingInline: space.s3, paddingBlockStart: space.s1, paddingBlockEnd: space.s4 },
  row: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr) var(--control-height-xs)",
    alignItems: "start",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s2,
  },
  dot: { marginTop: space.s1_5 },
});

export function NotificationsBadge() {
  const t = useT();
  const workspace = useWorkspace();
  const settingsPane = useSettingsPaneForIntent("notifications");
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const { messages } = useNotifications();
  const log = useSyncExternalStore(messages.subscribe, messages.snapshot, messages.snapshot);
  const { markRead, clearAll } = messages;
  const unread = unreadNotificationCount(log);
  const messageIdPrefix = useId();

  return (
    <Popover.Root>
      <Popover.Trigger
        render={
          <IconButton
            ref={trigger}
            icon={iconGlyph("bell")}
            size="sm"
            quiet
            badge={notificationBadgeText(unread) ?? undefined}
            aria-label={
              unread > 0
                ? t("status.notifications.unread", { count: unread })
                : t("status.notifications")
            }
          />
        }
      />
      <Popover.Content
        ref={panel}
        initialFocus={panel}
        side="top"
        align="start"
        sideOffset={6}
        aria-label={t("notifications.title")}
        className={stylex.props(styles.panel).className}
      >
        <SectionLabel
          className={stylex.props(styles.header).className}
          trailing={
            <>
              {settingsPane !== PLUGINS_PANE && (
                <IconButton
                  icon={iconGlyph("settings")}
                  size="sm"
                  aria-label={t("notifications.settings")}
                  onClick={() =>
                    openWorkspaceSettingsPane(workspace, settingsPane, trigger.current ?? undefined)
                  }
                />
              )}
              {log.length > 0 && (
                <IconButton
                  icon={iconGlyph("trash")}
                  size="sm"
                  aria-label={t("notifications.clearAll")}
                  onClick={() => {
                    panel.current?.focus();
                    clearAll();
                  }}
                />
              )}
            </>
          }
        >
          {t("notifications.title")}
        </SectionLabel>
        {log.length === 0 ? (
          <Metadata className={stylex.props(styles.empty).className}>
            {t("notifications.empty.title")}
          </Metadata>
        ) : (
          <ul role="list" {...stylex.props(styles.list)}>
            {log.toReversed().map((entry) => (
              <NotificationRow
                key={entry.id}
                entry={entry}
                messageId={`${messageIdPrefix}-${entry.id}`}
                markRead={markRead}
              />
            ))}
          </ul>
        )}
      </Popover.Content>
    </Popover.Root>
  );
}

function NotificationRow({
  entry,
  messageId,
  markRead,
}: {
  entry: NotificationEntry;
  messageId: string;
  markRead(id: string): void;
}) {
  const t = useT();
  const row = useRef<HTMLLIElement>(null);
  return (
    <li ref={row} tabIndex={-1} {...stylex.props(styles.row)}>
      <StatusDot tone={dotTone[entry.level]} className={stylex.props(styles.dot).className} />
      <div {...stylex.props(vocab.fill)}>
        <div
          id={messageId}
          {...stylex.props(vocab.wrapText, entry.read && vocab.muted, typeStep.uiMd)}
        >
          {entry.message}
        </div>
        <div {...stylex.props(vocab.faint, typeStep.uiSm)}>{formatRelative(entry.timestamp)}</div>
      </div>
      {entry.read ? (
        <span className="sr-only">{t("notifications.read")}</span>
      ) : (
        <IconButton
          icon={iconGlyph("check")}
          size="xs"
          aria-label={t("notifications.markRead")}
          aria-describedby={messageId}
          onClick={() => {
            row.current?.focus({ preventScroll: true });
            markRead(entry.id);
          }}
        />
      )}
    </li>
  );
}
