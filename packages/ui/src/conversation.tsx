import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useCallback, useState, type ReactNode } from "react";
import { ContentVisibility } from "./content-visibility";
import { LatestButton } from "./latest-button";
import { ReadingList, type ReadingListHandle } from "./reading-list";
import { selectionDurationMs } from "./selection-motion";
import { Skeleton, SkeletonGroup } from "./skeleton";
import {
  corner,
  edge,
  layout,
  leading,
  radius,
  space,
  type,
} from "./tokens.stylex";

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
  loading: {
    gap: "calc(1lh - 0.65em)",
    paddingBlockStart: space.s4,
    lineHeight: leading.prose,
  },
  loadingSent: {
    alignSelf: "flex-end",
    width: "40%",
    height: `calc(1lh + 2 * ${space.s2_5})`,
    marginBlockEnd: space.s4,
  },
  loadingLine: { height: "0.65em", borderRadius: radius.xs },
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
      <LatestButton label={latestLabel} list={reader?.list} atEnd={atEnd} />
    </div>
  );
}

/** Holds the place of a transcript being read. */
export function TranscriptLoading({
  label,
  columnClassName,
}: {
  label: string;
  columnClassName?: string;
}) {
  return (
    <SkeletonGroup
      label={label}
      className={clsx(
        stylex.props(styles.fill, type.prose, styles.loading).className,
        columnClassName ?? stylex.props(styles.column).className,
      )}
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
