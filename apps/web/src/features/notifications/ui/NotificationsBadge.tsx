import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useSyncExternalStore } from "react";
import { SectionLabel } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { Badge, Button, Metadata, vocab, Tooltip, Icon, Popover } from "@flame/ui";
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
  reader: {
    overflowY: "auto",
    overscrollBehavior: "contain",
    minHeight: 0,
  },
  list: {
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
  operationRow: { gridTemplateColumns: "auto minmax(0, 1fr) auto" },
  dot: { marginTop: space.s1_5 },
  detail: { overflowWrap: "anywhere" },
  action: { alignSelf: "center" },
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
  const operations = log.filter((entry) => entry.operation);
  const notices = log.filter((entry) => !entry.operation);
  const messageIdPrefix = useId();
  const rows = (entries: readonly NotificationEntry[]) =>
    entries
      .toReversed()
      .map((entry) => (
        <NotificationRow
          key={entry.id}
          entry={entry}
          messageId={`${messageIdPrefix}-${entry.id}`}
          markRead={markRead}
          origin={trigger}
        />
      ));

  const badge = notificationBadgeText(unread);
  return (
    <Popover>
      <Tooltip.Button
        ref={trigger}
        aria-label={
          unread > 0
            ? t("status.notifications.unread", { count: unread })
            : t("status.notifications")
        }
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={iconGlyph("bell")} size="sm" />
        {badge && (
          <Badge color="accent" variant="primary" size="sm" placement="top-right">
            {badge}
          </Badge>
        )}
      </Tooltip.Button>
      <Popover.Content
        placement="top start"
        ref={panel}
        initialFocus={panel}
        aria-label={t("notifications.title")}
        className={stylex.props(styles.panel).className}
      >
        <Popover.Dialog>
          <SectionLabel
            className={stylex.props(styles.header).className}
            trailing={
              <>
                {settingsPane !== PLUGINS_PANE && (
                  <Tooltip>
                    <Button
                      aria-label={t("notifications.settings")}
                      onClick={() =>
                        openWorkspaceSettingsPane(
                          workspace,
                          settingsPane,
                          trigger.current ?? undefined,
                        )
                      }
                      variant="ghost"
                      isIconOnly
                      size="sm"
                    >
                      <Icon glyph={iconGlyph("settings")} size="sm" />
                    </Button>
                    <Tooltip.Content>{t("notifications.settings")}</Tooltip.Content>
                  </Tooltip>
                )}
                {log.some((entry) => !entry.operation?.pending) && (
                  <Tooltip>
                    <Button
                      aria-label={t("notifications.clearAll")}
                      onClick={() => {
                        panel.current?.focus();
                        clearAll();
                      }}
                      variant="ghost"
                      isIconOnly
                      size="sm"
                    >
                      <Icon glyph={iconGlyph("trash")} size="sm" />
                    </Button>
                    <Tooltip.Content>{t("notifications.clearAll")}</Tooltip.Content>
                  </Tooltip>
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
            <div {...stylex.props(styles.reader)}>
              {operations.length > 0 && (
                <>
                  <SectionLabel className={stylex.props(styles.header).className}>
                    {t("notifications.operations")}
                  </SectionLabel>
                  <ul
                    role="list"
                    aria-label={t("notifications.operations")}
                    {...stylex.props(styles.list)}
                  >
                    {rows(operations)}
                  </ul>
                </>
              )}
              {notices.length > 0 && (
                <ul role="list" {...stylex.props(styles.list)}>
                  {rows(notices)}
                </ul>
              )}
            </div>
          )}
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}

function NotificationRow({
  entry,
  messageId,
  markRead,
  origin,
}: {
  entry: NotificationEntry;
  messageId: string;
  markRead(id: string): void;
  origin: { readonly current: HTMLButtonElement | null };
}) {
  const t = useT();
  const row = useRef<HTMLLIElement>(null);
  const operation = entry.operation;
  const pending = operation?.pending === true;
  const action = operation?.action;
  const hasNamedResult = Boolean(action && operation?.detail);
  const summary = hasNamedResult ? operation?.detail : entry.message;
  const detail = hasNamedResult ? entry.message : operation?.detail;
  return (
    <li ref={row} tabIndex={-1} {...stylex.props(styles.row, action && styles.operationRow)}>
      <StatusDot
        tone={pending ? "running" : dotTone[entry.level]}
        className={stylex.props(styles.dot).className}
      />
      <div {...stylex.props(vocab.fill)}>
        <div
          id={messageId}
          {...stylex.props(vocab.wrapText, entry.read && vocab.muted, typeStep.uiMd)}
        >
          {summary}
        </div>
        {detail && <div {...stylex.props(styles.detail, vocab.muted, typeStep.uiSm)}>{detail}</div>}
        {!operation && (
          <div {...stylex.props(vocab.faint, typeStep.uiSm)}>{formatRelative(entry.timestamp)}</div>
        )}
      </div>
      {action ? (
        <Button
          aria-describedby={messageId}
          onClick={({ currentTarget }) => {
            if (operation.scope.aborted) return;
            markRead(entry.id);
            action.open(origin.current ?? currentTarget);
          }}
          variant="ghost"
          size="sm"
          {...stylex.props(styles.action)}
        >
          {action.label}
        </Button>
      ) : pending ? null : entry.read ? (
        <span className="sr-only">{t("notifications.read")}</span>
      ) : (
        <Tooltip>
          <Button
            aria-label={t("notifications.markRead")}
            aria-describedby={messageId}
            onClick={() => {
              row.current?.focus({ preventScroll: true });
              markRead(entry.id);
            }}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={iconGlyph("check")} size="xs" />
          </Button>
          <Tooltip.Content>{t("notifications.markRead")}</Tooltip.Content>
        </Tooltip>
      )}
    </li>
  );
}
