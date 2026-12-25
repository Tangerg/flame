import * as stylex from "@stylexjs/stylex";
import { ArrowDown, ChevronDown } from "@flame/icons/react";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Button } from "./button";
import { ContentVisibility } from "./content-visibility";
import { handoffFocus } from "./focus";
import { Icon } from "./font-scale";
import { ReadingList, type ReadingListHandle } from "./reading-list";
import { selectionDurationMs } from "./selection-motion";
import { Skeleton, SkeletonGroup } from "./skeleton";
import {
  color,
  corner,
  edge,
  layout,
  leading,
  motion,
  space,
  surface,
  type,
} from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const READING_WIDTH = "45rem";
const besides = (width: string) =>
  `max(${layout.edgeGutter}, (${width} - ${READING_WIDTH}) / 2)`;

const holdsNotice = ":has(> [data-slot='notice'])";

const styles = stylex.create({
  fill: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minHeight: 0,
    minWidth: 0,
  },
  // Lines stay short enough to read however wide the panel is.
  column: { minWidth: 0, paddingInline: besides("100%") },
  // The scroller keeps room for its focus ring on both sides and for a scrollbar
  // at the end. The talk stays in line with the dock all the same.
  row: {
    minWidth: 0,
    paddingInlineStart: `calc(${besides("100cqi")} - ${edge.focusInset})`,
    paddingInlineEnd: `calc(${besides("100cqi")} + ${edge.focusInset} - (100cqi - 100%))`,
  },
  header: {
    display: { default: null, ":empty": "none" },
    paddingBlock: `${space.s3} ${space.s2}`,
  },
  footer: { paddingBlockEnd: space.s4 },
  first: { paddingBlockStart: space.s2 },
  joined: { paddingBlockStart: { default: null, [holdsNotice]: space.s3 } },
  close: { paddingBlockStart: { default: space.s2, [holdsNotice]: space.s3 } },
  apart: { paddingBlockStart: space.s4 },
  farApart: { paddingBlockStart: space.s6 },
  behind: { display: "none" },
  dock: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    // A tall request scrolls, so that some of the talk stays in view.
    maxHeight: "75%",
    paddingBlockStart: space.s2,
    paddingBlockEnd: layout.compactGutter,
  },
  transcript: { position: "relative", containerType: "inline-size" },
  loading: { gap: space.s2_5, paddingBlockStart: space.s4 },
  loadingSent: {
    alignSelf: "flex-end",
    width: "40%",
    height: "calc(1lh + 2 * 0.625rem)",
    marginBlockEnd: space.s2,
  },
  loadingLine: { height: "0.65em" },
  latest: {
    "--button-bg": surface.floating,
    position: "absolute",
    zIndex: 1,
    insetBlockEnd: space.s1,
    insetInlineStart: "calc(50% - var(--button-size) / 2)",
    boxShadow: { ":not(:focus-visible)": "var(--surface-shadow)" },
    transitionProperty: "translate, opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  atEnd: { translate: `0 ${space.s1_5}`, opacity: 0 },
  sent: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-end",
    containerType: "inline-size",
  },
  bubble: {
    maxInlineSize: "min(100cqi, max(75cqi, 24rem))",
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
    color: color.foreground,
    backgroundColor: "var(--app-user-message-surface)",
    lineHeight: leading.body,
  },
  words: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  folded: { maxHeight: "7lh", overflow: "hidden" },
  fading: {
    maskImage: "linear-gradient(to bottom, #000 calc(100% - 2lh), transparent)",
  },
  fold: {
    marginBlockStart: space.s1,
    marginInlineStart: `calc(-1 * ${space.s3})`,
  },
});

/**
 * A talk with an agent over the dock its reader answers in. It fills an
 * `edgeToEdge` panel.
 */
export function Conversation({
  instead,
  dock,
  children,
}: {
  /** Read in the place of the talk, which stays where it is behind it. */
  instead?: ReactNode;
  /** Stays in view below: what waits for the reader, and their next message. */
  dock: ReactNode;
  /** A `Transcript`, or what stands there until something was said. */
  children: ReactNode;
}) {
  const isBehind = Boolean(instead);
  return (
    <div data-slot="conversation" {...stylex.props(styles.fill)}>
      <ContentVisibility visible={!isBehind}>
        <div {...stylex.props(styles.fill, isBehind && styles.behind)}>
          {children}
        </div>
      </ContentVisibility>
      {instead}
      <div
        data-slot="conversation-dock"
        {...stylex.props(styles.column, styles.dock)}
      >
        {dock}
      </div>
    </div>
  );
}

/** What an item is to its reader, which decides how it stands apart from the one before. */
export type TranscriptPart = "sent" | "reply" | "activity";

function gapBetween(before: TranscriptPart | undefined, part: TranscriptPart) {
  if (!before) return styles.first;
  if (part === "sent") return styles.farApart;
  if (before === "sent") return styles.apart;
  return before === "activity" && part === "activity"
    ? styles.joined
    : styles.close;
}

export interface TranscriptProps<T> {
  label: string;
  /** What was said and done, the oldest first. */
  items: readonly T[];
  keyOf(item: T): string;
  partOf(item: T): TranscriptPart;
  renderItem(item: T): ReactNode;
  /** Before the first item. */
  header?: ReactNode;
  /** After the last item: what goes on now. */
  footer?: ReactNode;
  /** Names the way back to the end for a reader who went up. */
  latestLabel: string;
}

/** Opens at its end and follows what comes, unless its reader went up to read. */
export function Transcript<T>({
  label,
  items,
  keyOf,
  partOf,
  renderItem,
  header,
  footer,
  latestLabel,
}: TranscriptProps<T>) {
  const [reader, setReader] = useState<{
    list: ReadingListHandle;
    atEnd: boolean;
  }>();
  const follow = useCallback(
    (list: ReadingListHandle, atEnd: boolean | undefined) =>
      setReader({ list, atEnd: atEnd !== false }),
    [],
  );
  const atEnd = reader?.atEnd !== false;
  const last = items.at(-1);
  const latest = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (atEnd && latest.current)
      handoffFocus(latest.current, reader?.list.getScrollableNode());
  }, [atEnd, reader]);
  return (
    <div {...stylex.props(styles.fill, styles.transcript)}>
      <ReadingList
        role="group"
        label={label}
        className="reading-focus-edge"
        data={items}
        keyExtractor={keyOf}
        onFollowChange={follow}
        arrival={(item) =>
          partOf(item) !== "sent"
            ? undefined
            : selectionDurationMs() > 0
              ? "glide"
              : "jump"
        }
        header={
          header && (
            <div {...stylex.props(styles.row, styles.header)}>{header}</div>
          )
        }
        footer={
          <div
            {...stylex.props(
              styles.row,
              gapBetween(last && partOf(last), "activity"),
              styles.footer,
            )}
          >
            {footer}
          </div>
        }
        renderItem={(item, index) => (
          <div
            {...stylex.props(
              styles.row,
              gapBetween(
                index > 0 ? partOf(items[index - 1]!) : undefined,
                partOf(item),
              ),
            )}
          >
            {renderItem(item)}
          </div>
        )}
      />
      <Tooltip.Button
        ref={latest}
        aria-label={latestLabel}
        variant="tertiary"
        isIconOnly
        inert={atEnd}
        onClick={() => {
          if (!reader) return;
          reader.list.getScrollableNode()?.focus({ preventScroll: true });
          void reader.list.scrollToEnd({
            animated: selectionDurationMs() > 0,
          });
        }}
        {...stylex.props(corner.pill, styles.latest, atEnd && styles.atEnd)}
      >
        <Icon glyph={ArrowDown} />
      </Tooltip.Button>
    </div>
  );
}

/** Holds the place of a transcript being read. */
export function TranscriptLoading({ label }: { label: string }) {
  return (
    <SkeletonGroup
      label={label}
      {...stylex.props(styles.fill, styles.column, styles.loading)}
    >
      <Skeleton {...stylex.props(corner.bubble, styles.loadingSent)} />
      {["92%", "100%", "64%"].map((width) => (
        <Skeleton
          key={width}
          {...stylex.props(styles.loadingLine)}
          style={{ width }}
        />
      ))}
    </SkeletonGroup>
  );
}

/** What the reader said. A long message is folded until they want to see all of it. */
export function SentMessage({
  labels,
  children,
}: {
  labels: { unfold: string; fold: string };
  children: string;
}) {
  const id = useId();
  const words = useRef<HTMLDivElement>(null);
  const [isLong, setLong] = useState(false);
  const [isOpen, setOpen] = useState(false);
  useLayoutEffect(() => {
    const element = words.current;
    if (!element || isOpen) return;
    const measure = () =>
      setLong(element.scrollHeight > element.clientHeight + 1);
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    measure();
    return () => observer.disconnect();
  }, [children, isOpen]);
  return (
    <div {...stylex.props(styles.sent)}>
      <div
        data-slot="sent-message"
        {...stylex.props(styles.bubble, corner.bubble, type.uiMd)}
      >
        <div
          ref={words}
          id={id}
          dir="auto"
          data-copyable=""
          {...stylex.props(
            styles.words,
            !isOpen && styles.folded,
            !isOpen && isLong && styles.fading,
          )}
        >
          {children}
        </div>
        {isLong && (
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={isOpen}
            aria-controls={id}
            onClick={() => setOpen(!isOpen)}
            {...stylex.props(styles.fold)}
          >
            {isOpen ? labels.fold : labels.unfold}
            <Icon
              glyph={ChevronDown}
              size="xs"
              style={{ rotate: isOpen ? "180deg" : undefined }}
            />
          </Button>
        )}
      </div>
    </div>
  );
}
