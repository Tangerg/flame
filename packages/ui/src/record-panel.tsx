import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  type ReactNode,
} from "react";
import { BackButton } from "./back-button";
import { handoffFocus, useFocusReturn } from "./focus";
import { isImeKey } from "./keyboard";
import { Panel, PanelTitle, Toolbar, type PanelProps } from "./panel";
import { layout } from "./tokens.stylex";

const styles = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    minWidth: 0,
  },
  behind: { display: "none" },
  actions: { display: "contents" },
});

export interface OpenedRecord {
  id: string;
  /** The row it was opened from, which takes the focus back. */
  row: HTMLElement;
  title: string;
  /** What can be done with the record. */
  actions?: ReactNode;
  backLabel: string;
  onBack(): void;
  children: ReactNode;
}

export interface RecordPanelProps extends Omit<
  PanelProps,
  "bodyViewportRef" | "bodyViewportLabelledBy"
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
  onKeyDown,
  children,
  ...panel
}: RecordPanelProps) {
  const title = useId();
  const body = useRef<HTMLDivElement>(null);
  const reading = useRef(false);
  const { openedFrom, finalFocus } = useFocusReturn();
  const id = opened?.id;
  useLayoutEffect(() => {
    const region = body.current;
    if (!region) return;
    if (opened) {
      openedFrom(opened.row);
      region.focus({ preventScroll: true });
    } else if (reading.current) {
      // An answer can close the record after its reader has gone elsewhere.
      const { activeElement, body: page } = region.ownerDocument;
      if (activeElement === page || region.contains(activeElement)) {
        const place = finalFocus();
        if (place) place.focus({ preventScroll: true });
      }
    }
    reading.current = opened !== undefined;
  }, [id]);
  // What can be done with a record may go while it stays: its reader stays too.
  const leaveToBody = useCallback((actions: HTMLElement | null) => {
    if (actions) return () => void handoffFocus(actions, body.current);
  }, []);
  return (
    <Panel
      {...panel}
      view={opened ? `record ${opened.id}` : `list ${view}`}
      bodyViewportRef={body}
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
        if (!event.repeat) opened.onBack();
      }}
      controls={
        opened ? (
          <Toolbar
            label={opened.title}
            actions={
              opened.actions && (
                <div ref={leaveToBody} {...stylex.props(styles.actions)}>
                  {opened.actions}
                </div>
              )
            }
          >
            <BackButton label={opened.backLabel} onClick={opened.onBack} />
            <PanelTitle
              id={title}
              size="sm"
              aria-level={2}
              // The title shares its line with the way back however long it is.
              style={{ flexBasis: 0 }}
            >
              {opened.title}
            </PanelTitle>
          </Toolbar>
        ) : (
          controls
        )
      }
    >
      {feedback}
      {opened && <Fragment key={opened.id}>{opened.children}</Fragment>}
      <div {...stylex.props(styles.list, Boolean(opened) && styles.behind)}>
        {children}
      </div>
    </Panel>
  );
}
