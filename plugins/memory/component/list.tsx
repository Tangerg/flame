import { useRef, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Bookmark, Ellipsis } from "@flame/icons/react";
import {
  Button,
  Dropdown,
  EmptyState,
  formatDay,
  Icon,
  ListRow,
  Notice,
  PanelSection,
  RecordBody,
  RecordGroup,
  RecordMeta,
  Toolbar,
  vocab,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { Filters } from "./useFilters";
import type { MemoryItem, MemoryState, Task } from "./useMemory";

// Installed component bundles use host UI styles without StyleX compilation.
const ROW = { gridTemplateColumns: "minmax(0, 1fr) auto" };
const WIDE = { gridColumn: "1 / -1" };
const FOOT = {
  ...WIDE,
  display: "flex",
  flexWrap: "wrap",
  alignItems: "center",
  justifyContent: "space-between",
  gap: token.layout.controlGap,
} as const;

interface ListProps {
  memory: MemoryState;
  context: WorkbenchContext;
  locale: string;
  /** What came of the last command, beside the memory it was about. */
  feedback: { id: string; notice: ReactNode } | undefined;
  open(task: Task, opener: HTMLElement): void;
  t: Translate;
}

export function MemoryList({
  items,
  shown,
  filters,
  ...row
}: ListProps & {
  items: readonly MemoryItem[];
  shown: readonly MemoryItem[];
  filters: Filters;
}) {
  const { t } = row;
  if (!shown.length)
    return (
      <EmptyState
        icon={Bookmark}
        size="compact"
        title={t(items.length ? "empty.filtered" : "empty.none")}
        action={
          items.length > 0 && (
            <Button variant="tertiary" size="sm" onClick={filters.clear}>
              {t("common.clearFilters")}
            </Button>
          )
        }
      />
    );
  const pending = shown.some(({ status }) => status === "pending");
  return (["pending", "active"] as const).map((status) => {
    const group = shown.filter((item) => item.status === status);
    const total = items.filter((item) => item.status === status).length;
    if (!group.length) return null;
    return (
      <PanelSection
        key={status}
        title={
          pending && (
            <>
              {t(`status.${status}`)}
              {"\u2002"}
              <RecordMeta>
                {group.length < total
                  ? t("status.matching", { matching: group.length, total })
                  : total}
              </RecordMeta>
            </>
          )
        }
      >
        <RecordGroup variant="list">
          {group.map((item) => (
            <MemoryRow key={item.id} {...row} item={item} />
          ))}
        </RecordGroup>
      </PanelSection>
    );
  });
}

// Names a row's controls by what it says, cut short enough to listen to.
function spokenName(content: string) {
  const line = content.replace(/\s+/gu, " ").trim();
  return line.length > 60 ? `${line.slice(0, 60).trimEnd()}…` : line;
}

function MemoryRow({
  item,
  memory: { busy, running, sent, pin, review },
  context,
  locale,
  feedback,
  open,
  t,
}: ListProps & { item: MemoryItem }) {
  const menu = useRef<HTMLButtonElement>(null);
  const session = useSessionOpener(context, t);
  const openSession = session.open;
  const name = spokenName(item.content);
  const more = t("actions.more", { name });
  const saved = item.status === "active";
  const decided = running && sent?.id === item.id ? sent.decision : undefined;
  return (
    <ListRow style={ROW}>
      <RecordBody>{item.content}</RecordBody>
      <span {...stylex.props(vocab.firstLine)}>
        <Dropdown>
          <Button ref={menu} aria-label={more} variant="ghost" isIconOnly>
            <Icon glyph={Ellipsis} />
          </Button>
          <Dropdown.Popover placement="bottom end" aria-label={more}>
            <Dropdown.Menu>
              <Dropdown.Item
                disabled={busy}
                onClick={() =>
                  open(
                    { kind: "edit", item, text: item.content },
                    menu.current!,
                  )
                }
              >
                {t("common.edit")}
              </Dropdown.Item>
              {saved && (
                <Dropdown.Item disabled={busy} onClick={() => pin(item)}>
                  {t(item.pinned ? "action.unpin" : "action.pin")}
                </Dropdown.Item>
              )}
              {item.sessionId && openSession && (
                <Dropdown.Item onClick={() => openSession(item.sessionId)}>
                  {t("common.openSession")}
                </Dropdown.Item>
              )}
              {saved && (
                <Dropdown.Item
                  variant="danger"
                  disabled={busy}
                  onClick={() => open({ kind: "delete", item }, menu.current!)}
                >
                  {t("common.delete")}
                </Dropdown.Item>
              )}
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      </span>
      <div style={FOOT}>
        <RecordMeta>
          {item.pinned && <span>{t("pinned")}</span>}
          <span>{t(`origin.${item.origin}`)}</span>
          <time dateTime={item.updatedAt}>
            {formatDay(locale, item.updatedAt)}
          </time>
        </RecordMeta>
        {!saved && (
          <Toolbar label={t("actions.for", { name })}>
            {(["reject", "approve"] as const).map((decision) => (
              <Button
                key={decision}
                variant={decision === "approve" ? "tertiary" : "ghost"}
                disabled={busy}
                focusableWhenDisabled
                isPending={decided === decision}
                onClick={() => review(item, decision)}
              >
                {t(decision)}
              </Button>
            ))}
          </Toolbar>
        )}
      </div>
      {feedback?.id === item.id && <div style={WIDE}>{feedback.notice}</div>}
      {session.failure && (
        <Notice status="warning" style={WIDE}>
          {session.failure.text}
        </Notice>
      )}
    </ListRow>
  );
}
