import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useCallback,
  useEffectEvent,
  useId,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type SyntheticEvent,
} from "react";
import { DecisionBar } from "./decision-bar";
import { ButtonPrimitive } from "../basic/button-primitive";
import { WholeCodeContext } from "../code-actions";
import { RAISED_SURFACE } from "../control-surface";
import { availableFocusTarget, isConcealed } from "../focus";
import { Icon } from "../basic/font-scale";
import { useHeadingTag } from "../heading-level";
import { isImeKey } from "../keyboard";
import { StepButton } from "./page-stepper";
import { ScrollFrame } from "../basic/scroll-frame";
import { useSharedRef } from "../shared-ref";
import { DetailContext, SurfaceContext } from "../surface-context";
import {
  color,
  leading,
  motion,
  radius,
  room,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  card: {
    display: "flex",
    flexGrow: 1,
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflow: "clip",
    color: color.foreground,
  },
  headline: {
    flexShrink: 0,
    margin: 0,
    fontWeight: weight.medium,
    lineHeight: leading.body,
    maxHeight: "min(12rem, 22dvh)",
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
  head: {
    display: "flex",
    width: "100%",
    alignItems: "baseline",
    gap: space.s3,
    paddingInline: space.s4,
    paddingBlock: `${space.s3_5} ${space.s0_5}`,
    textAlign: "start",
  },
  words: {
    flex: 1,
    minWidth: 0,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    textWrap: "pretty",
  },
  note: { flexShrink: 0, color: color.muted, fontWeight: weight.regular },
  toggle: {
    cursor: "var(--cursor-interactive)",
    borderRadius: radius.composer,
    "--request-caret": { default: color.muted, ":hover": color.foreground },
  },
  folded: {
    paddingBlockEnd: space.s3_5,
    backgroundColor: {
      "@media (hover: hover)": { ":hover": surface.surfaceTertiary },
    },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
  },
  caret: {
    alignSelf: "center",
    color: "var(--request-caret)",
    transitionProperty: "rotate, color",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  // The card stands on the composer, so it opens upwards.
  raises: { rotate: "180deg" },
  panel: {
    display: "grid",
    flexGrow: 1,
    minHeight: 0,
    gridTemplateRows: "1fr",
    opacity: 1,
    transitionProperty: "grid-template-rows, opacity",
    transitionTimingFunction: motion.easeOut,
    transitionDuration: motion.med,
  },
  collapsed: {
    gridTemplateRows: "0fr",
    opacity: 0,
    transitionDuration: motion.fast,
  },
  content: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflow: "clip",
  },
  description: {
    flexShrink: 0,
    paddingInline: space.s4,
    lineHeight: leading.body,
    color: color.muted,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  scroller: { overscrollBehavior: "contain" },
  subject: {
    [room.source]: "none",
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: `${space.s2} ${space.s1}`,
  },
  footer: {
    // Its last button stands over the composer's.
    paddingInline: `${space.s4} ${space.s2}`,
    paddingBlock: space.s2,
    marginBlockStart: "auto",
  },
  progress: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    // The first arrow stands on the text edge, not its button.
    marginInlineStart: "calc((var(--icon-sm) - var(--control-height-sm)) / 2)",
    color: color.muted,
  },
  count: {
    minWidth: space.s10,
    textAlign: "center",
    fontVariantNumeric: "tabular-nums",
  },
  busy: { pointerEvents: "none" },
});

function stop(event: SyntheticEvent) {
  event.preventDefault();
  event.stopPropagation();
}

export interface RequestCardHandle {
  /** Unfolds the card and puts the keyboard on its first control. */
  open(): void;
}

export interface RequestCardProps {
  question: string;
  questionId?: string;
  /** One quiet line about the question. */
  description?: ReactNode;
  note?: string;
  /** The question alone stays in view while the reader looks at something else. */
  isFoldable?: boolean;
  /** Takes the Escape key from within the card. One that folds does so by itself. */
  onEscape?(): void;
  progress?: {
    index: number;
    count: number;
    labels: { current: string; previous: string; next: string };
    onChange(index: number): void;
    hint?: ReactNode;
  };
  /** An answer is on its way. The card stays as it was answered and takes no other. */
  pendingLabel?: string;
  /** Puts the keyboard where the answer is written, when that is not on the card. */
  focusAnswer?(): void;
  /** What can be done with the question itself, apart from its answers. */
  leading?: ReactNode;
  answers: ReactNode;
  children?: ReactNode;
  handle?: Ref<RequestCardHandle>;
  ref?: Ref<HTMLElement>;
}

export function RequestCard({
  question,
  questionId,
  description,
  note,
  isFoldable,
  onEscape,
  progress,
  pendingLabel,
  focusAnswer,
  leading: aside,
  answers,
  children,
  handle,
  ref,
}: RequestCardProps) {
  const id = useId();
  const title = questionId ?? id;
  const bodyId = useId();
  const Heading = useHeadingTag();
  const card = useRef<HTMLElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const editing = useRef<HTMLElement | null>(null);
  const [isFolded, setFolded] = useState(false);
  const [opening, setOpening] = useState<{ origin: Element | null }>();
  const isOpen = !isFoldable || !isFolded;
  const hasFocus = useRef(false);
  const shown = useRef({ title, opening });
  const open = useCallback(() => {
    setFolded(false);
    setOpening({ origin: card.current?.ownerDocument.activeElement ?? null });
  }, []);
  useImperativeHandle(handle, () => ({ open }), [open]);
  function fold() {
    toggle.current?.focus({ preventScroll: true });
    setFolded(true);
  }

  const focusElsewhere = useEffectEvent(() => {
    if (focusAnswer) {
      focusAnswer();
    } else {
      card.current?.focus();
    }
  });
  useLayoutEffect(() => {
    const before = shown.current;
    shown.current = { title, opening };
    if (title !== before.title) editing.current = null;
    const region = panel.current;
    const opened = opening !== before.opening ? opening : undefined;
    if (!region) return;
    // The next question leaves the focus alone when it is elsewhere.
    if (!opened && (title === before.title || !hasFocus.current)) return;
    const doc = region.ownerDocument;
    const origin = opened ? opened.origin : doc.activeElement;
    let canceled = false;
    queueMicrotask(() => {
      const active = doc.activeElement;
      const ownsFocus =
        active === origin ||
        active === card.current ||
        (!origin?.isConnected && active === doc.body);
      if (canceled || !region.isConnected || isConcealed(region) || !ownsFocus)
        return;
      // Folding keeps the field mounted with its original caret and selection.
      const field = editing.current;
      if (availableFocusTarget(field) && region.contains(field)) {
        field.focus();
        return;
      }
      region.querySelector("[data-reading-scroll]")?.scrollTo({ top: 0 });
      const target =
        region.querySelector<HTMLElement>(
          '[aria-checked="true"]:not(:disabled)',
        ) ??
        region.querySelector<HTMLElement>(
          ':is([role="radio"], [role="checkbox"], textarea, input:not([type="hidden"])):not(:disabled)',
        );
      if (target) {
        target.focus();
        // As the Tab key does, so that typing takes the place of what is proposed.
        if (target instanceof HTMLInputElement) target.select();
      } else {
        focusElsewhere();
      }
    });
    return () => {
      canceled = true;
    };
  }, [title, opening]);

  // The step that had the focus can go while the card stays.
  useLayoutEffect(() => {
    const node = card.current;
    if (!node || !hasFocus.current) return;
    const { activeElement, body } = node.ownerDocument;
    if (activeElement === body) node.focus({ preventScroll: true });
  });

  const escape = isFoldable ? (isOpen ? fold : undefined) : onEscape;
  const headline = (
    <>
      <span id={title} {...stylex.props(styles.words)}>
        {question}
      </span>
      {note && <span {...stylex.props(styles.note, type.uiSm)}>{note}</span>}
    </>
  );
  return (
    <section
      ref={useSharedRef(card, ref)}
      tabIndex={-1}
      aria-labelledby={title}
      aria-busy={pendingLabel ? true : undefined}
      data-slot="request"
      data-focus-inset=""
      onFocus={() => {
        hasFocus.current = true;
      }}
      onBlur={({ currentTarget, relatedTarget }) => {
        if (!currentTarget.contains(relatedTarget)) hasFocus.current = false;
      }}
      onKeyDown={(event) => {
        if (
          !escape ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !event.currentTarget.contains(event.target as Node)
        ) {
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        if (!event.repeat) escape();
      }}
      {...stylex.props(RAISED_SURFACE.face, styles.card, type.uiMd)}
    >
      <Heading {...stylex.props(styles.headline, type.uiMd)}>
        {isFoldable ? (
          <ButtonPrimitive
            ref={toggle}
            aria-expanded={isOpen}
            aria-controls={bodyId}
            data-focus-inset=""
            onClick={isOpen ? fold : open}
            {...stylex.props(
              styles.head,
              styles.toggle,
              !isOpen && styles.folded,
            )}
          >
            {headline}
            <Icon
              glyph={ChevronDown}
              size="sm"
              {...stylex.props(styles.caret, !isOpen && styles.raises)}
            />
          </ButtonPrimitive>
        ) : (
          <span {...stylex.props(styles.head)}>{headline}</span>
        )}
      </Heading>
      <div
        ref={panel}
        id={bodyId}
        inert={!isOpen}
        {...stylex.props(styles.panel, !isOpen && styles.collapsed)}
      >
        <div
          onFocusCapture={({ target }) => {
            editing.current =
              target instanceof HTMLTextAreaElement ||
              (target instanceof HTMLInputElement &&
                target.selectionStart !== null)
                ? target
                : null;
          }}
          onClickCapture={pendingLabel ? stop : undefined}
          onKeyDownCapture={
            pendingLabel
              ? (event) => {
                  if (event.key !== "Tab" && event.key !== "Escape") {
                    stop(event);
                  }
                }
              : undefined
          }
          {...stylex.props(styles.content, !!pendingLabel && styles.busy)}
        >
          <SurfaceContext value>
            {description && (
              <div {...stylex.props(styles.description, type.uiSm)}>
                {description}
              </div>
            )}
            {children && (
              <ScrollFrame
                contentElement={
                  <div
                    {...stylex.props(styles.subject)}
                    style={{ minWidth: 0 }}
                  />
                }
                {...stylex.props(styles.scroller)}
              >
                <WholeCodeContext value>
                  <DetailContext value>{children}</DetailContext>
                </WholeCodeContext>
              </ScrollFrame>
            )}
            <DecisionBar
              {...stylex.props(styles.footer)}
              pendingLabel={pendingLabel}
              leading={
                aside ||
                (progress && progress.count > 1 && (
                  <>
                    <div {...stylex.props(styles.progress, type.uiSm)}>
                      <StepButton
                        previous
                        label={progress.labels.previous}
                        onStep={
                          progress.index > 0
                            ? () => progress.onChange(progress.index - 1)
                            : undefined
                        }
                      />
                      <span {...stylex.props(styles.count)}>
                        {progress.labels.current}
                      </span>
                      <StepButton
                        label={progress.labels.next}
                        onStep={
                          progress.index + 1 < progress.count
                            ? () => progress.onChange(progress.index + 1)
                            : undefined
                        }
                      />
                    </div>
                    {progress.hint}
                  </>
                ))
              }
            >
              {answers}
            </DecisionBar>
          </SurfaceContext>
        </div>
      </div>
    </section>
  );
}
