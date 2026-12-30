import { Bell, Check, Settings, Trash } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { type ReactNode, useId } from "react";
import { Badge } from "../basic/badge";
import { Button } from "../basic/button";
import { useFocusExit } from "../focus";
import { Icon } from "../basic/font-scale";
import { HeadingLevel, useHeadingTag } from "../heading-level";
import { Metadata } from "../basic/metadata";
import { Popover } from "../basic/popover";
import { usePopoverExit } from "../basic/popover-exit";
import { ScrollRegion } from "../basic/scroll-region";
import { StatusDot, type StatusDotState } from "../basic/status-dot";
import { color, leading, radius, space, type, weight } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  panel: {
    display: "flex",
    flexDirection: "column",
    overflow: "hidden",
    width: "min(23rem, var(--available-width))",
    maxHeight: "min(30rem, var(--available-height))",
    borderRadius: radius.floatingPanel,
  },
  header: { paddingInline: space.s3, paddingBlock: space.s2, flexShrink: 0 },
  title: {
    flex: 1,
    minWidth: 0,
    margin: 0,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
  empty: { paddingInline: space.s3, paddingBlockEnd: space.s4 },
  reader: {
    minHeight: 0,
    overscrollBehavior: "contain",
    paddingBlockStart: 0,
    paddingBlockEnd: space.s2,
    containerType: "inline-size",
  },
  group: {
    margin: 0,
    paddingInline: space.s3,
    paddingBlock: space.s1,
    fontWeight: weight.medium,
    color: color.muted,
  },
  list: {
    listStyle: "none",
    padding: 0,
    margin: 0,
    ":not(:last-child)": { paddingBlockEnd: space.s3 },
  },
  row: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr) auto",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s2,
    alignItems: "start",
    lineHeight: leading.body,
    ":focus-visible": {
      outline: "var(--focus-ring)",
      outlineOffset: "var(--focus-inset-offset)",
    },
  },
  result: {
    gridTemplateColumns: {
      default: "auto minmax(0, 1fr) fit-content(40%)",
      "@container (width < 17rem)": "auto minmax(0, 1fr)",
    },
  },
  text: { minWidth: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  open: {
    alignSelf: "center",
    minWidth: 0,
    overflowWrap: "anywhere",
    "@container (width < 17rem)": { gridColumnStart: 2, justifySelf: "start" },
  },
});

interface FeedAction {
  label: string;
  onOpen(origin: HTMLElement): void;
}

export interface FeedEntry {
  id: string;
  title: string;
  detail?: string;
  time?: string;
  state?: StatusDotState;
  read?: boolean;
  action?: FeedAction;
}

export interface UpdateFeedProps {
  labels: {
    title: string;
    trigger(unread: number): string;
    empty: string;
    clear: string;
    markRead: string;
    read: string;
  };
  groups: readonly {
    id: string;
    title?: string;
    entries: readonly FeedEntry[];
  }[];
  settings?: FeedAction;
  onRead(id: string): void;
  onClear(): void;
}

export function UpdateFeed({
  labels,
  groups,
  settings,
  onRead,
  onClear,
}: UpdateFeedProps) {
  const place = usePopoverExit();
  const Heading = useHeadingTag();
  const exit = useFocusExit(() =>
    place.content.current?.focus({ preventScroll: true }),
  );
  const shown = groups.filter((group) => group.entries.length > 0);
  let unread = 0;
  let clearable = false;
  for (const group of shown) {
    for (const entry of group.entries) {
      if (!entry.read) unread++;
      if (entry.state !== "running") clearable = true;
    }
  }
  function open(action: FeedAction) {
    const origin = place.opener.current;
    if (!origin) return;
    place.leave();
    action.onOpen(origin);
  }
  return (
    <Popover actionsRef={place.actionsRef}>
      <Tooltip.Button
        ref={place.opener}
        aria-label={labels.trigger(unread)}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={Bell} />
        {unread > 0 && (
          <Badge
            aria-hidden
            color="accent"
            variant="primary"
            size="sm"
            placement="top-right"
          >
            {unread > 9 ? "9+" : unread}
          </Badge>
        )}
      </Tooltip.Button>
      <Popover.Content
        ref={place.content}
        placement="top start"
        initialFocus={place.initialFocus}
        finalFocus={place.finalFocus}
        aria-label={labels.title}
        className={stylex.props(styles.panel).className}
      >
        <div {...stylex.props(vocab.lineTight, styles.header)}>
          <Heading {...stylex.props(styles.title, type.uiMd)}>
            {labels.title}
          </Heading>
          {settings && (
            <Tooltip.Button
              ref={exit}
              aria-label={settings.label}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={() => open(settings)}
            >
              <Icon glyph={Settings} />
            </Tooltip.Button>
          )}
          {clearable && (
            <Tooltip.Button
              ref={exit}
              aria-label={labels.clear}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={() => {
                place.content.current?.focus({ preventScroll: true });
                onClear();
              }}
            >
              <Icon glyph={Trash} />
            </Tooltip.Button>
          )}
        </div>
        {shown.length === 0 ? (
          <Metadata className={stylex.props(styles.empty).className}>
            {labels.empty}
          </Metadata>
        ) : (
          <ScrollRegion
            label={labels.title}
            focusMode="overflow"
            styles={styles.reader}
          >
            <HeadingLevel>
              {shown.map((group) => (
                <FeedGroup key={group.id} title={group.title}>
                  {group.entries.map((entry) => (
                    <FeedRow
                      key={entry.id}
                      entry={entry}
                      exit={exit}
                      labels={labels}
                      onRead={onRead}
                      open={open}
                    />
                  ))}
                </FeedGroup>
              ))}
            </HeadingLevel>
          </ScrollRegion>
        )}
      </Popover.Content>
    </Popover>
  );
}

function FeedGroup({
  title,
  children,
}: {
  title?: string;
  children: ReactNode;
}) {
  const Heading = useHeadingTag();
  const id = useId();
  return (
    <>
      {title && (
        <Heading id={id} {...stylex.props(styles.group, type.uiXs)}>
          {title}
        </Heading>
      )}
      <ul
        role="list"
        aria-labelledby={title ? id : undefined}
        {...stylex.props(styles.list)}
      >
        {children}
      </ul>
    </>
  );
}

function FeedRow({
  entry,
  labels,
  onRead,
  open,
  exit,
}: Pick<UpdateFeedProps, "labels" | "onRead"> & {
  entry: FeedEntry;
  open(action: FeedAction): void;
  exit: ReturnType<typeof useFocusExit>;
}) {
  const title = useId();
  const { id, state, action, read } = entry;
  const onButtonExit = useFocusExit((from) =>
    from.closest("li")?.focus({ preventScroll: true }),
  );
  const running = state === "running";
  return (
    <li
      ref={exit}
      tabIndex={-1}
      {...stylex.props(
        styles.row,
        type.uiMd,
        !!action && !running && styles.result,
      )}
    >
      <span {...stylex.props(vocab.firstLine)}>
        <StatusDot state={state} />
      </span>
      <div {...stylex.props(styles.text)}>
        <div id={title} {...stylex.props(read && vocab.muted)}>
          {entry.title}
        </div>
        {entry.detail && (
          <div {...stylex.props(vocab.muted, type.uiSm)}>{entry.detail}</div>
        )}
        {entry.time && (
          <div {...stylex.props(vocab.faint, type.uiSm)}>{entry.time}</div>
        )}
        {read && <span className="sr-only">{labels.read}</span>}
      </div>
      {!running &&
        (action ? (
          <Button
            ref={onButtonExit}
            variant="ghost"
            size="sm"
            aria-describedby={title}
            {...stylex.props(styles.open)}
            onClick={() => {
              if (!read) onRead(id);
              open(action);
            }}
          >
            {action.label}
          </Button>
        ) : (
          !read && (
            <Tooltip.Button
              ref={onButtonExit}
              variant="ghost"
              size="sm"
              isIconOnly
              aria-label={labels.markRead}
              aria-describedby={title}
              onClick={({ currentTarget }) => {
                currentTarget.closest("li")?.focus({ preventScroll: true });
                onRead(id);
              }}
            >
              <Icon glyph={Check} />
            </Tooltip.Button>
          )
        ))}
    </li>
  );
}
