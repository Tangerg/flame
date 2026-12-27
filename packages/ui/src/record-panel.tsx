import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  useContext,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { BackButton } from "./back-button";
import { caretToEnd, handoffFocus, reveal, useFocusReturn } from "./focus";
import { isImeKey } from "./keyboard";
import { useSharedRef } from "./shared-ref";
import {
  Panel,
  PanelFeedback,
  PanelTitle,
  Toolbar,
  type PanelProps,
} from "./panel";
import { layout, type, weight } from "./tokens.stylex";

const styles = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    minWidth: 0,
  },
  behind: { display: "none" },
  actions: { display: "contents" },
  heading: {
    display: "flex",
    alignItems: "start",
    gap: layout.controlGap,
    flex: "1 1 0",
    minWidth: "min-content",
  },
  // The first line of a long name stands in line with the buttons on both sides.
  name: {
    flex: 1,
    paddingBlock:
      "calc((max(var(--control-height-sm), var(--control-target-min)) - 1lh) / 2)",
    fontWeight: weight.semibold,
    // Holds room for the first words. Where they do not fit beside the commands,
    // those go below, which no width or container query can tell from the name.
    "::before": {
      content: "attr(data-name)",
      display: "block",
      height: 0,
      maxWidth: "12rem",
      overflow: "hidden",
      whiteSpace: "nowrap",
      visibility: "hidden",
    },
  },
});

/** The way back from an opened record, its name and what can be done with it. */
export function RecordBar({
  title,
  titleId,
  heading,
  backLabel,
  backDisabled,
  onBack,
  actions,
}: Pick<
  OpenedRecord,
  "title" | "heading" | "backLabel" | "backDisabled" | "onBack"
> & {
  titleId?: string;
  actions?: ReactNode;
}) {
  return (
    // Without a place for them the bar would be built anew once its actions go.
    <Toolbar label={title} actions={<>{actions}</>}>
      <div {...stylex.props(styles.heading)}>
        <BackButton
          label={backLabel}
          disabled={backDisabled}
          onClick={onBack}
        />
        <div
          id={titleId}
          data-name={title}
          {...stylex.props(styles.name, type.displaySm)}
        >
          {heading ?? (
            <PanelTitle size="sm" aria-level={2}>
              {title}
            </PanelTitle>
          )}
        </div>
      </div>
    </Toolbar>
  );
}

interface Opened {
  /** Where the bar over the record has room for its commands. */
  bar: HTMLElement | null;
  body: RefObject<HTMLElement | null>;
}

const OpenedContext = createContext<Opened>({
  bar: null,
  body: { current: null },
});

/**
 * What can be done with the opened record, beside its name. Whichever part of the
 * record knows it says so. The commands may go while the record stays: whoever
 * was at them goes on in the record.
 */
export function RecordActions({ children }: { children: ReactNode }) {
  const { bar, body } = useContext(OpenedContext);
  useLayoutEffect(() => {
    if (bar) return () => void handoffFocus(bar, body.current);
  }, [bar, body]);
  return bar && createPortal(children, bar);
}

export interface OpenedRecord {
  id: string;
  /**
   * The row it was opened from, which takes the focus back. The list does when a
   * link opened the record.
   */
  row?: HTMLElement;
  title: string;
  heading?: ReactNode;
  /** Names the part of the record that is shown, as `view` does for the list. */
  view?: string;
  backLabel: string;
  backDisabled?: boolean;
  onBack(): void;
  /** Takes the focus instead of the record's body, such as the field of a conversation. */
  initialFocus?: RefObject<HTMLElement | null>;
  children: ReactNode;
}

export interface RecordPanelProps extends Omit<
  PanelProps,
  "bodyViewportLabelledBy"
> {
  opened: OpenedRecord | undefined;
  /** What is said above the list and above an opened record alike. */
  feedback?: ReactNode;
  /** The list. */
  children: ReactNode;
}

/**
 * A panel whose records open in the place of their list. The record's name and
 * the way back stand where the list's controls were, and its body takes the
 * focus, so that the keyboard scrolls it. The list is kept behind it: the focus
 * comes back to the row, or to the next one if that row left meanwhile.
 */
export function RecordPanel({
  view = "",
  opened,
  feedback,
  controls,
  bodyViewportRef,
  onKeyDown,
  children,
  ...panel
}: RecordPanelProps) {
  const title = useId();
  const body = useRef<HTMLDivElement>(null);
  const viewport = useSharedRef(body, bodyViewportRef);
  const shown = useRef<{ id: string | undefined }>(undefined);
  const [bar, setBar] = useState<HTMLElement | null>(null);
  const context = useMemo(() => ({ bar, body }), [bar]);
  const { openedFrom, finalFocus } = useFocusReturn();
  const id = opened?.id;
  const row = opened?.row;
  useLayoutEffect(() => {
    const region = body.current;
    if (!region) return;
    const before = shown.current;
    shown.current = { id };
    if (opened) {
      if (row || before?.id !== id) openedFrom(row ?? region);
      // Whoever opened the panel with the record decides where the focus goes.
      if (before && before.id !== id) {
        const place = opened.initialFocus?.current ?? region;
        place.focus({ preventScroll: true });
        if (place instanceof HTMLTextAreaElement) caretToEnd(place);
      }
    } else if (before?.id !== undefined) {
      // An answer can close the record after its reader has gone elsewhere.
      const { activeElement, body: page } = region.ownerDocument;
      if (activeElement === page || region.contains(activeElement)) {
        const place = finalFocus();
        if (place) {
          place.focus({ preventScroll: true });
          if (place !== region && region.contains(place)) reveal(place);
        }
      }
    }
  }, [id, row]);
  return (
    <Panel
      {...panel}
      view={
        opened ? `record ${opened.id} ${opened.view ?? ""}` : `list ${view}`
      }
      bodyViewportRef={viewport}
      bodyViewportLabelledBy={opened ? title : undefined}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        if (
          !opened ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          // A dialog opened from here is not inside.
          !event.currentTarget.contains(event.target as Node)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        if (!event.repeat && !opened.backDisabled) opened.onBack();
      }}
      controls={
        opened ? (
          <RecordBar
            title={opened.title}
            titleId={title}
            heading={opened.heading}
            backLabel={opened.backLabel}
            backDisabled={opened.backDisabled}
            onBack={opened.onBack}
            actions={<div ref={setBar} {...stylex.props(styles.actions)} />}
          />
        ) : (
          controls
        )
      }
    >
      <PanelFeedback>{feedback}</PanelFeedback>
      {opened && (
        <OpenedContext key={opened.id} value={context}>
          {opened.children}
        </OpenedContext>
      )}
      <div {...stylex.props(styles.list, Boolean(opened) && styles.behind)}>
        {children}
      </div>
    </Panel>
  );
}
