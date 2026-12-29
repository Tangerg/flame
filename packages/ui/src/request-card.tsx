import { ChevronDown, CircleQuestion } from "@flame/icons/react";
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
import { CARD_SURFACE } from "./control-surface";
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

const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflow: "clip",
    color: color.foreground,
  },
  head: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s1,
    paddingInline: space.s4,
    paddingBlock: `${space.s3} ${space.s2}`,
  },
  question: {
    flex: "1 1 16rem",
    minWidth: 0,
    margin: 0,
    fontWeight: weight.medium,
    lineHeight: leading.body,
    overflowWrap: "anywhere",
    textWrap: "pretty",
  },
  headline: {
    flexShrink: 0,
    maxHeight: "min(12rem, 22cqh)",
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
  toggle: {
    display: "flex",
    alignItems: "center",
    minHeight: "max(var(--control-target-min), var(--control-height-lg))",
    width: "100%",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
    textAlign: "start",
    borderRadius: radius.card,
    cursor: "var(--cursor-interactive)",
    backgroundColor: { "@media (hover: hover)": { ":hover": surface.hover } },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
  },
  caret: {
    flexShrink: 0,
    color: color.muted,
    transitionProperty: "rotate",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  folded: { rotate: "180deg" },
  panel: {
    display: "grid",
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
  scroller: { overscrollBehavior: "contain" },
  subject: {
    "--code-max-height": "none",
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: `${space.s0_5} ${space.s1}`,
  },
  footer: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s2,
    paddingInline: {
      default: space.s4,
      "@container (max-height: 30rem)": space.s3,
    },
    paddingBlock: `${space.s2} ${space.s3}`,
  },
  progress: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    marginInlineEnd: "auto",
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
});

export interface RequestCardHandle {
  open(): void;
}

export interface RequestCardProps {
  question: string;
  questionId?: string;
  note?: string;
  disclosure?: { ref?: Ref<RequestCardHandle> };
  progress?: {
    index: number;
    count: number;
    labels: { current: string; previous: string; next: string };
    onChange(index: number): void;
    hint?: ReactNode;
  };
  pendingLabel?: string;
  answers: ReactNode;
  children?: ReactNode;
  ref?: Ref<HTMLElement>;
}

function RequestCardRoot({
  question,
  questionId,
  note,
  disclosure,
  progress,
  pendingLabel,
  answers,
  children,
  ref,
}: RequestCardProps) {
  const id = useId();
  const title = questionId ?? id;
  const bodyId = useId();
  const Heading = useHeadingTag();
  const card = useRef<HTMLElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const reading = useRef<HTMLDivElement>(null);
  const editing = useRef<HTMLElement | null>(null);
  const [opening, setOpening] = useState<{ origin: Element | null } | null>(
    null,
  );
  const expanded = !disclosure || !!opening;
  const shown = useRef({ title, opening });
  const open = useCallback(() => {
    setOpening({ origin: toggle.current?.ownerDocument.activeElement ?? null });
  }, []);
  useImperativeHandle(disclosure?.ref, () => ({ open }), [open]);
  function close() {
    toggle.current?.focus({ preventScroll: true });
    setOpening(null);
  }

  useLayoutEffect(() => {
    const before = shown.current;
    shown.current = { title, opening };
    if (title !== before.title) editing.current = null;
    const region = reading.current;
    const opened = opening !== before.opening ? opening : null;
    if (!region || !expanded || (!opened && title === before.title)) return;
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
      region.scrollTop = 0;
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
  }, [title, opening, expanded]);

  return (
    <section
      ref={useSharedRef(card, ref)}
      tabIndex={-1}
      aria-labelledby={title}
      data-slot="request"
      data-focus-inset=""
      onKeyDown={(event) => {
        if (
          !disclosure ||
          !expanded ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !event.currentTarget.contains(event.target as Node)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        close();
      }}
      {...stylex.props(CARD_SURFACE.face, styles.card, type.uiMd)}
    >
      <div {...stylex.props(styles.headline, !disclosure && styles.head)}>
        <Heading {...stylex.props(styles.question, type.uiMd)}>
          {disclosure ? (
            <ButtonPrimitive
              ref={toggle}
              aria-expanded={expanded}
              aria-controls={bodyId}
              data-focus-inset=""
              onClick={expanded ? close : open}
              {...stylex.props(styles.toggle)}
            >
              <Icon
                glyph={CircleQuestion}
                {...stylex.props(vocab.hold, vocab.accent)}
              />
              <span
                id={title}
                {...stylex.props(vocab.fill, !expanded && vocab.truncate)}
              >
                {question}
              </span>
              <Icon
                glyph={ChevronDown}
                size="sm"
                {...stylex.props(styles.caret, !expanded && styles.folded)}
              />
            </ButtonPrimitive>
          ) : (
            <span id={title}>{question}</span>
          )}
        </Heading>
        {note && <span {...stylex.props(vocab.muted, type.uiSm)}>{note}</span>}
      </div>
      <div
        id={bodyId}
        inert={!expanded}
        {...stylex.props(styles.panel, !expanded && styles.collapsed)}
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
          {...stylex.props(styles.content)}
        >
          <SurfaceContext value>
            {children && (
              <ScrollFrame
                ref={reading}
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
              {progress && progress.count > 1 && (
                <>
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
                </>
              )}
              <div {...stylex.props(styles.answers)}>
                {pendingLabel && (
                  <Spinner size="sm" aria-label={pendingLabel} />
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
