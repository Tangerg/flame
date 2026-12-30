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
import { BackButton } from "../basic/back-button";
import {
  availableFocusTarget,
  caretToEnd,
  handoffFocus,
  isReaderAt,
  recordRow,
  reveal,
  useFocusReturn,
} from "../focus";
import { isImeKey } from "../keyboard";
import { selectAllInReader } from "../reader-selection";
import { useSharedRef } from "../shared-ref";
import {
  Panel,
  PanelFeedback,
  PanelTitle,
  type PanelProps,
} from "../basic/panel";
import { Toolbar } from "../basic/toolbar";
import { layout, type, weight } from "../tokens.stylex";

const styles = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    minWidth: 0,
  },
  behind: { display: "none" },
  actions: { display: "contents", "--ghost-hang-end": "inherit" },
  footer: {
    display: { default: "block", ":empty": "none" },
    flexShrink: 0,
    minWidth: 0,
    paddingBlockEnd: "var(--panel-block)",
  },
  heading: {
    "--ghost-hang": 1,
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
          {heading || (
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
  footer: HTMLElement | null;
  body: RefObject<HTMLElement | null>;
}

const OpenedContext = createContext<Opened>({
  bar: null,
  footer: null,
  body: { current: null },
});

export function RecordActions({
  placement = "header",
  children,
}: {
  placement?: "header" | "footer";
  children: ReactNode;
}) {
  const { bar, footer, body } = useContext(OpenedContext);
  const host = placement === "footer" ? footer : bar;
  useLayoutEffect(() => {
    if (host) return () => void handoffFocus(host, body.current);
  }, [host, body]);
  return host && createPortal(children, host);
}

export interface OpenedRecord {
  id: string;
  /** The row itself, or a ref for an opener that remounts with the controls. */
  row?: HTMLElement | RefObject<HTMLElement | null>;
  title: string;
  heading?: ReactNode;
  /** Names the part of the record that is shown, as `view` does for the list. */
  view?: string;
  backLabel: string;
  backDisabled?: boolean;
  onBack(): void;
  /** Takes the focus instead of the record's body, such as the field of a conversation. */
  initialFocus?: RefObject<HTMLElement | null>;
  reader?: {
    source: RefObject<HTMLElement | null>;
    clearSelection?(): void;
  };
  children: ReactNode;
}

export interface RecordPanelProps extends Omit<
  PanelProps,
  "bodyViewportLabelledBy" | "footer"
> {
  opened: OpenedRecord | undefined;
  listPending?: boolean;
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
  listPending = false,
  feedback,
  controls,
  bodyViewportRef,
  onFocusCapture,
  onKeyDown,
  children,
  ...panel
}: RecordPanelProps) {
  const title = useId();
  const body = useRef<HTMLDivElement>(null);
  const viewport = useSharedRef(body, bodyViewportRef);
  const list = useRef<HTMLDivElement>(null);
  const shown = useRef<{
    id?: string;
    awaiting?: string;
    row?: OpenedRecord["row"];
  }>(undefined);
  const [bar, setBar] = useState<HTMLElement | null>(null);
  const [footer, setFooter] = useState<HTMLElement | null>(null);
  const context = useMemo(() => ({ bar, footer, body }), [bar, footer]);
  const { openedFrom, finalFocus } = useFocusReturn();
  // Also in a dialog or a menu opened from here.
  const focused = useRef<EventTarget>(null);
  const id = opened?.id;
  const row = opened?.row;
  useLayoutEffect(() => {
    const region = body.current;
    if (!region) return;
    const before = shown.current;
    shown.current = { id, row };
    const { activeElement } = region.ownerDocument;
    // A record can come back by itself, with its session.
    const isReaderHere =
      activeElement === focused.current || isReaderAt(region);
    if (opened) {
      if (before?.id !== id || before?.row !== row) {
        openedFrom(row && !("current" in row) ? row : region);
      }
      // Whoever opened the panel with the record decides where the focus goes.
      if (before && before.id !== id && isReaderHere) {
        const target = opened.initialFocus?.current;
        const place = availableFocusTarget(target) ? target : region;
        place.focus({ preventScroll: true });
        if (place instanceof HTMLTextAreaElement) caretToEnd(place);
      }
      return;
    }
    const returning = before?.id ?? before?.awaiting;
    if (returning === undefined || !isReaderHere) return;
    if (before?.awaiting !== undefined && activeElement !== region) return;
    const from = before?.row;
    let place = from && "current" in from ? from.current : from;
    if (!availableFocusTarget(place) && list.current) {
      place = recordRow(list.current, returning);
    }
    if (!availableFocusTarget(place)) place = finalFocus() || region;
    if (place === region && listPending) {
      shown.current = { awaiting: returning, row: from };
    }
    place.focus({ preventScroll: true });
    if (place !== region && region.contains(place)) reveal(place);
  }, [id, row, listPending]);
  return (
    <Panel
      {...panel}
      view={
        opened ? `record ${opened.id} ${opened.view ?? ""}` : `list ${view}`
      }
      bodyViewportRef={viewport}
      bodyViewportLabelledBy={opened ? title : undefined}
      footer={
        opened && <div ref={setFooter} {...stylex.props(styles.footer)} />
      }
      onFocusCapture={(event) => {
        onFocusCapture?.(event);
        focused.current = event.target;
      }}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        const reader = opened?.reader;
        if (reader?.source.current) {
          selectAllInReader(event, reader.source.current);
        }
        if (
          !opened ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          // A dialog opened from here is not inside.
          !event.currentTarget.contains(event.target as Node)
        ) {
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        if (event.repeat) return;
        if (reader?.clearSelection) {
          reader.clearSelection();
        } else if (!opened.backDisabled) {
          opened.onBack();
        }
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
      <div
        ref={list}
        {...stylex.props(styles.list, Boolean(opened) && styles.behind)}
      >
        {children}
      </div>
    </Panel>
  );
}
