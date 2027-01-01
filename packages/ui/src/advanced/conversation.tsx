import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  createContext,
  use,
  useLayoutEffect,
  useState,
  type ReactNode,
} from "react";
import { LatestButton } from "./latest-button";
import { ReadingList, useReadingState } from "./reading-list";
import { useScrollbarRoom } from "./reading-scrollbar";
import { noticeMark } from "../basic/notice.stylex";
import { Retained } from "../basic/retained";
import { Skeleton, SkeletonGroup } from "../basic/skeleton";
import { layout, leading, radius, space, type } from "../tokens.stylex";

const holdsNotice = `:has(> ${noticeMark.box})`;

const styles = stylex.create({
  fill: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minHeight: 0,
    minWidth: 0,
  },
  // Lines stay short enough to read however wide the panel is.
  column: {
    minWidth: 0,
    paddingInline: `max(${layout.edgeGutter}, (100% - ${layout.readingWidth}) / 2)`,
  },
  header: {
    display: { default: null, ":empty": "none" },
    paddingBlock: `${space.s3} ${space.s2}`,
  },
  footer: { display: { default: null, ":empty": "none" } },
  first: { paddingBlockStart: space.s2 },
  joined: { paddingBlockStart: { default: null, [holdsNotice]: space.s3 } },
  close: { paddingBlockStart: { default: space.s2, [holdsNotice]: space.s3 } },
  apart: { paddingBlockStart: space.s4 },
  farApart: { paddingBlockStart: space.s6 },
  // Both have the same room, so the talk is not laid out anew behind the other.
  places: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gridTemplateRows: "minmax(0, 1fr)",
    flex: 1,
    minHeight: 0,
  },
  place: { gridArea: "1 / 1" },
  dock: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    // A tall request scrolls, so that some of the talk stays in view.
    maxHeight: "75%",
    paddingBlockStart: space.s2,
    paddingBlockEnd: layout.compactGutter,
  },
  transcript: { position: "relative" },
  viewport: { scrollbarGutter: "stable both-edges" },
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
    borderRadius: radius.xl,
  },
  loadingLine: { height: "0.65em", borderRadius: radius.xs },
});

const ScrollbarRoom = createContext<(room: number) => void>(() => {});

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
  const [scrollbarRoom, setScrollbarRoom] = useState(0);
  return (
    <div data-slot="conversation" {...stylex.props(styles.fill)}>
      <div {...stylex.props(styles.places)}>
        <Retained shown={!instead} {...stylex.props(styles.fill, styles.place)}>
          <ScrollbarRoom value={setScrollbarRoom}>{children}</ScrollbarRoom>
        </Retained>
        {instead && (
          <div {...stylex.props(styles.fill, styles.place)}>{instead}</div>
        )}
      </div>
      <div
        data-slot="conversation-dock"
        {...stylex.props(styles.column, styles.dock)}
        style={{ marginInline: scrollbarRoom / 2 }}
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
  const [reader, follow] = useReadingState();
  const scrollbarRoom = useScrollbarRoom(reader?.list);
  const tellRoom = use(ScrollbarRoom);
  useLayoutEffect(() => {
    tellRoom(scrollbarRoom);
    return () => tellRoom(0);
  }, [tellRoom, scrollbarRoom]);
  const last = items.at(-1);
  return (
    <div {...stylex.props(styles.fill, styles.transcript)}>
      <ReadingList
        role="group"
        label={label}
        className={stylex.props(styles.viewport).className}
        data={items}
        keyExtractor={keyOf}
        onFollowChange={follow}
        isOwn={(item) => partOf(item) === "sent"}
        keepsStart={(item) => partOf(item) === "reply"}
        header={
          header && (
            <div {...stylex.props(styles.column, styles.header)}>{header}</div>
          )
        }
        footer={
          <div
            {...stylex.props(
              styles.column,
              gapBetween(last && partOf(last), "activity"),
              styles.footer,
            )}
          >
            {footer}
          </div>
        }
        endRoom={space.s4}
        renderItem={(item, index) => (
          <div
            {...stylex.props(
              styles.column,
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
      <LatestButton label={latestLabel} reader={reader} />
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
      <Skeleton {...stylex.props(styles.loadingSent)} />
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
