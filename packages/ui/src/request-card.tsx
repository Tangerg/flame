import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useCallback,
  useId,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
} from "react";
import { Button, type ButtonProps } from "./button";
import { ButtonPrimitive } from "./button-primitive";
import { WholeCodeContext } from "./code-block";
import { RAISED_SURFACE } from "./control-surface";
import { availableFocusTarget, isConcealed } from "./focus";
import { Icon } from "./font-scale";
import { useHeadingTag } from "./heading-level";
import { isImeKey } from "./keyboard";
import { StepButton } from "./page-stepper";
import { ScrollFrame } from "./scroll-frame";
import { useSharedRef } from "./shared-ref";
import { Spinner } from "./spinner";
import { SurfaceContext } from "./surface-context";
import {
  color,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import { vocab } from "./vocabulary";

const appear = stylex.keyframes({ from: { opacity: 0 } });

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
    maxHeight: "min(12rem, 22cqh)",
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
    backgroundColor: { "@media (hover: hover)": { ":hover": surface.hover } },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
  },
  caret: {
    flexShrink: 0,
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
    overflowWrap: "anywhere",
  },
  scroller: { overscrollBehavior: "contain" },
  subject: {
    "--code-max-height": "none",
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: `${space.s2} ${space.s1}`,
  },
  footer: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s2,
    marginBlockStart: "auto",
    // Its last button stands over the composer's.
    paddingInline: `${space.s4} ${space.s2}`,
    paddingBlock: space.s2,
  },
  start: {
    "--ghost-hang": 1,
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    gap: space.s2,
    marginInlineEnd: "auto",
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
  answers: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    maxWidth: "100%",
    gap: space.s2,
  },
  action: { minWidth: 0, flexShrink: 1, textAlign: "center" },
  busy: { pointerEvents: "none" },
  waiting: {
    display: "flex",
    animationName: appear,
    animationDuration: motion.med,
    // Most answers arrive sooner than a spinner can be read.
    animationDelay: "400ms",
    animationFillMode: "backwards",
  },
});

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
  /** An answer is on its way, so no other can be given. */
  pendingLabel?: string;
  /** What can be done with the question itself, apart from its answers. */
  start?: ReactNode;
  answers: ReactNode;
  children?: ReactNode;
  handle?: Ref<RequestCardHandle>;
  ref?: Ref<HTMLElement>;
}

function RequestCardRoot({
  question,
  questionId,
  description,
  note,
  isFoldable,
  onEscape,
  progress,
  pendingLabel,
  start,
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

  useLayoutEffect(() => {
    const before = shown.current;
    shown.current = { title, opening };
    if (title !== before.title) editing.current = null;
    const region = panel.current;
    const opened = opening !== before.opening ? opening : undefined;
    if (!region || (!opened && title === before.title)) return;
    const doc = region.ownerDocument;
    const origin = opened ? opened.origin : doc.activeElement;
    let canceled = false;
    queueMicrotask(() => {
      const active = doc.activeElement;
      const ownsFocus =
        active === origin || (!origin?.isConnected && active === doc.body);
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
      (target ?? card.current)?.focus();
    });
    return () => {
      canceled = true;
    };
  }, [title, opening]);

  // The step that had the focus can go while the card stays.
  const hasFocus = useRef(false);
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
                <WholeCodeContext value>{children}</WholeCodeContext>
              </ScrollFrame>
            )}
            <div {...stylex.props(styles.footer)}>
              {start && <div {...stylex.props(styles.start)}>{start}</div>}
              {progress && progress.count > 1 && (
                <div {...stylex.props(styles.start)}>
                  <div {...stylex.props(styles.progress, type.uiSm)}>
                    <StepButton
                      previous
                      label={progress.labels.previous}
                      onStep={
                        progress.index > 0 && !pendingLabel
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
                        progress.index + 1 < progress.count && !pendingLabel
                          ? () => progress.onChange(progress.index + 1)
                          : undefined
                      }
                    />
                  </div>
                  {progress.hint}
                </div>
              )}
              <div {...stylex.props(styles.answers)}>
                {pendingLabel && (
                  <span {...stylex.props(styles.waiting)}>
                    <Spinner size="sm" aria-label={pendingLabel} />
                  </span>
                )}
                {answers}
              </div>
            </div>
          </SurfaceContext>
        </div>
      </div>
    </section>
  );
}

function RequestAction({ onClick, ...props }: ButtonProps) {
  return (
    <Button
      size="sm"
      {...props}
      {...stylex.props(styles.action)}
      onClick={(event) => {
        if (event.detail <= 1) onClick?.(event);
      }}
    />
  );
}

export const RequestCard = Object.assign(RequestCardRoot, {
  Action: RequestAction,
});
