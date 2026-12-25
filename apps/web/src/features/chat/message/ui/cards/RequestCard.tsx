import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useRef, type ReactNode, type Ref } from "react";
import type { Request } from "@flame/runtime-client/wire";
import { Button, ButtonPrimitive, isConcealed, Spinner, vocab, type ButtonProps } from "@flame/ui";
import {
  color,
  leading,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
  weight,
} from "@flame/ui/tokens.stylex";
import { type QuestionBody } from "@/features/agent/public/contentBlock";
import { Icon, Surface } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { messageStyles as ms } from "@/features/chat/message/ui/messageStyles";

const styles = stylex.create({
  card: { display: "flex", minHeight: 0, flexDirection: "column" },
  head: {
    flexShrink: 0,
    minWidth: 0,
    maxHeight: "min(12rem, 22cqh)",
    overflowY: "auto",
    overscrollBehavior: "contain",
    textWrap: "pretty",
    overflowWrap: "anywhere",
    fontWeight: weight.medium,
    lineHeight: leading.body,
    color: color.foreground,
  },
  prompt: {
    display: "block",
    paddingInline: space.s4,
    paddingTop: space.s3,
    paddingBottom: space.s2,
  },
  toggle: {
    display: "flex",
    alignItems: "center",
    minHeight: "max(var(--control-target-min), var(--control-height-lg))",
    borderRadius: radius.card,
    width: "100%",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
    textAlign: "start",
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
  foldedCaret: { rotate: "180deg" },
  panel: {
    display: "grid",
    minHeight: 0,
    gridTemplateRows: "1fr",
    opacity: 1,
    transitionProperty: "grid-template-rows, opacity",
    transitionTimingFunction: motion.easeOut,
    transitionDuration: motion.med,
  },
  collapsed: { gridTemplateRows: "0fr", opacity: 0, transitionDuration: motion.fast },
  content: { minHeight: 0, display: "flex", flexDirection: "column", overflow: "clip" },
  reading: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
    // The card's content inset; ChoiceList bleeds its row fills back out by s2.
    paddingInline: space.s4,
    paddingTop: { default: space.s1, "@container (max-height: 30rem)": 0 },
  },
  footer: {
    flexShrink: 0,
    paddingInline: { default: space.s4, "@container (max-height: 30rem)": space.s3 },
    paddingBottom: { default: space.s4, "@container (max-height: 30rem)": space.s3 },
  },
  actions: { display: "flex", alignItems: "center", maxWidth: "100%", gap: space.s2 },
  action: { minWidth: 0, flexShrink: 1, textAlign: "center" },
});

/** Folds the card to its prompt. It opens anew with each `opening`. */
interface RequestDisclosure {
  opening: { origin: Element | null } | null;
  toggle: Ref<HTMLButtonElement>;
  onToggle(): void;
}

export interface QuestionProps<Type extends QuestionBody["type"] = QuestionBody["type"]> {
  body: Extract<QuestionBody, { type: Type }>;
  /** What the answer is given to, while it can be answered here. */
  request: Request | undefined;
  disclosure?: RequestDisclosure;
}

interface Props {
  /** Another prompt in its place takes over the focus. */
  promptId: string;
  prompt: string;
  disclosure?: RequestDisclosure;
  pending: boolean;
  /** Stands before the actions. */
  aside?: ReactNode;
  actions: ReactNode;
  children: ReactNode;
}

export function RequestCard({
  promptId,
  prompt,
  disclosure,
  pending,
  aside,
  actions,
  children,
}: Props) {
  const t = useT();
  const panelId = useId();
  const card = useRef<HTMLDivElement>(null);
  const reading = useRef<HTMLDivElement>(null);
  const opening = disclosure?.opening ?? null;
  const expanded = !disclosure || opening !== null;
  const shown = useRef({ promptId, opening });

  useLayoutEffect(() => {
    const before = shown.current;
    shown.current = { promptId, opening };
    const region = reading.current;
    if (!region) return;
    const doc = region.ownerDocument;
    const opened = opening !== before.opening ? opening : null;
    if (!opened && promptId === before.promptId) return;
    const origin = opened ? opened.origin : doc.activeElement;
    let canceled = false;
    // Let composite items publish their roving indexes before moving page focus.
    queueMicrotask(() => {
      const active = doc.activeElement;
      const ownsFocus = active === origin || (!origin?.isConnected && active === doc.body);
      if (canceled || !region.isConnected || isConcealed(region) || !ownsFocus) return;
      region.scrollTop = 0;
      const target =
        region.querySelector<HTMLElement>('[aria-checked="true"]:not(:disabled)') ??
        region.querySelector<HTMLElement>(
          ':is([role="radio"], [role="checkbox"], textarea, input:not([type="hidden"])):not(:disabled)',
        );
      (target ?? card.current)?.focus();
    });
    return () => {
      canceled = true;
    };
  }, [promptId, opening]);

  return (
    <Surface
      ref={card}
      inset="none"
      tabIndex={-1}
      role="group"
      aria-labelledby={promptId}
      data-slot="question-request-surface"
      data-chrome-focus
      className={stylex.props(ms.cardClip, styles.card).className}
    >
      <h3 aria-labelledby={promptId} {...stylex.props(styles.head, typeStep.uiMd)}>
        {disclosure ? (
          <ButtonPrimitive
            ref={disclosure.toggle}
            aria-expanded={expanded}
            aria-controls={panelId}
            data-focus-inset=""
            onClick={disclosure.onToggle}
            {...stylex.props(styles.toggle)}
          >
            <Icon name="question" size="md" {...stylex.props(vocab.hold, vocab.accent)} />
            <span id={promptId} {...stylex.props(vocab.fill, !expanded && vocab.truncate)}>
              {prompt}
            </span>
            <Icon
              name="chevron-down"
              size="sm"
              {...stylex.props(styles.caret, !expanded && styles.foldedCaret)}
            />
          </ButtonPrimitive>
        ) : (
          <span id={promptId} {...stylex.props(styles.prompt)}>
            {prompt}
          </span>
        )}
      </h3>
      <div
        id={panelId}
        inert={!expanded}
        {...stylex.props(styles.panel, !expanded && styles.collapsed)}
      >
        <div {...stylex.props(styles.content)}>
          <div ref={reading} {...stylex.props(styles.reading)}>
            {children}
          </div>
          <div {...stylex.props(ms.cardActions, styles.footer)}>
            {aside}
            <div {...stylex.props(styles.actions)}>
              {pending && <Spinner size="sm" aria-label={t("common.loading")} />}
              {actions}
            </div>
          </div>
        </div>
      </div>
    </Surface>
  );
}

export function RequestAction(props: ButtonProps) {
  return <Button size="sm" {...props} {...stylex.props(styles.action)} />;
}
