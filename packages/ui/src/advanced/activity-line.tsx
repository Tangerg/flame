import * as stylex from "@stylexjs/stylex";
import { PanelRight } from "@flame/icons/react";
import { clsx } from "clsx";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
  type ReactNode,
  type Ref,
} from "react";
import { actionVisibility } from "../action-visibility";
import { ActivityText, type ActivityValue } from "../basic/activity-text";
import { ButtonPrimitive } from "../basic/button-primitive";
import { ContentVisibility, useContentVisible } from "../content-visibility";
import { controlStyles } from "../control.styles";
import { Disclosure } from "../basic/disclosure";
import { useClippedPath } from "../basic/file-path";
import { handoffFocus } from "../focus";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { SurfaceContext } from "../surface-context";
import { themeTiming, useMotionDisabled } from "../theme-motion";
import {
  color,
  layout,
  leading,
  motion,
  room,
  space,
  type,
} from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { toneInk } from "../tone-ink";
import { vocab } from "../vocabulary";

const PLAIN = "@media (forced-colors: active)";

export const activityLine = stylex.create({
  row: {
    "--activity-focus": { default: 0, ":focus-visible": 1 },
    minHeight: layout.controlHeight,
    lineHeight: leading.body,
  },
  // Prose takes at least the room of a line, so either can give way to the other in place.
  text: {
    minHeight: layout.controlHeight,
    paddingBlock: `calc((${layout.controlHeight} - 1lh) / 2)`,
  },
  // On what a line begins with, inside its trigger.
  focusMark: {
    position: "relative",
    "::before": {
      content: '""',
      position: "absolute",
      insetBlock: 0,
      insetInlineStart: `calc(-1 * ${space.s1_5})`,
      borderInlineStartWidth: "2px",
      borderInlineStartStyle: "solid",
      borderRadius: 999,
      borderInlineStartColor: {
        default: "var(--focus)",
        "@media (forced-colors: active)": "Highlight",
      },
      opacity: "var(--activity-focus)",
    },
  },
});

const TRIGGER = '[data-slot="activity-trigger"]';

/** The line of the first activity in an element, where the focus goes. */
export function activityTrigger(element: Element): HTMLElement | null {
  return element.querySelector<HTMLElement>(TRIGGER);
}

/** Whether an activity in an element shows what it came to. */
export function hasOpenActivity(element: Element): boolean {
  return element.querySelector(`${TRIGGER}[aria-expanded="true"]`) !== null;
}

const passing = stylex.keyframes({
  from: {
    transform: "translateX(calc(var(--activity-direction) * -200% / 3))",
  },
  to: { transform: "none" },
});

const styles = stylex.create({
  header: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    "--activity-ink": { default: color.muted, ":hover": color.foreground },
    "--activity-detail": {
      default: color.foregroundFaint,
      ":hover": color.muted,
    },
    "--activity-veil": {
      default: `color-mix(in srgb, ${room.ground} 32%, transparent)`,
      ":hover": "transparent",
    },
  },
  current: {
    "--activity-ink": color.foreground,
    "--activity-detail": color.muted,
    "--activity-veil": "transparent",
  },
  trigger: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    alignItems: "center",
    paddingBlock: space.s0_5,
    paddingInlineEnd: space.s1,
    paddingInlineStart: 0,
    textAlign: "start",
    gap: space.s2,
    color: "var(--activity-ink)",
  },
  mark: {
    display: "grid",
    placeItems: "center",
    flexShrink: 0,
    height: "var(--icon-md)",
    width: "var(--icon-md)",
  },
  place: { position: "relative", display: "flex", minWidth: 0 },
  words: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
    rowGap: 0,
  },
  // It gives way to the status down to this much, then the status goes below.
  subject: {
    display: "flex",
    flex: "1 1 8rem",
    minWidth: 0,
    maxWidth: "max-content",
    alignItems: "center",
    gap: space.s2,
  },
  replaced: {
    position: "absolute",
    insetBlock: 0,
    insetInlineStart: 0,
    width: "max-content",
    flexWrap: "nowrap",
  },
  active: {
    "--activity-detail": color.foreground,
    [room.folderInk]: color.foreground,
    color: color.foreground,
  },
  // One light runs over all the words: the gap in a veil. Only the place of the veil changes, so
  // that nothing is painted again.
  light: {
    "--activity-direction": { default: 1, ":dir(rtl)": -1 },
    position: "relative",
    overflow: "clip",
    "::after": {
      content: { default: '""', [PLAIN]: "none" },
      position: "absolute",
      insetBlock: 0,
      insetInlineStart: 0,
      width: "300%",
      pointerEvents: "none",
      backgroundImage:
        "linear-gradient(90deg, var(--activity-veil) 40%, transparent, var(--activity-veil) 60%)",
      animationName: passing,
      animationDuration: "calc(2200ms * var(--motion-scale))",
      animationTimingFunction: "linear",
      animationIterationCount: "infinite",
    },
  },
  lightAtRest: { "::after": { animationPlayState: "paused" } },
  phrase: { display: "flex", minWidth: 0, maxWidth: "100%" },
  // A share of the line. The words themselves are as wide as what they say.
  verb: { flexShrink: 0, maxWidth: "60cqi" },
  detail: { color: "var(--activity-detail)", lineHeight: leading.snug },
  full: { width: "100%" },
  status: {
    display: { default: "flex", ":empty": "none" },
    flexShrink: 0,
    alignItems: "center",
    flexWrap: "wrap",
    maxWidth: "100%",
    overflowWrap: "anywhere",
    gap: space.s1_5,
    rowGap: 0,
    color: color.foregroundFaint,
    fontVariantNumeric: "tabular-nums",
  },
  note: {
    minWidth: 0,
    flex: "1 1 0",
    // Nothing of it on a line that is less than 21rem wide.
    maxWidth: "clamp(0px, (100% - 21rem) * 999, 100%)",
    color: color.foregroundFaint,
  },
  side: {
    display: "flex",
    flexShrink: 0,
    marginInlineEnd:
      "calc(var(--spacing) + (var(--control-height-sm) - var(--icon-md)) / 2)",
  },
  fold: { marginInlineStart: `calc(-1 * ${space.s1})` },
  end: {
    display: { default: "flex", ":empty": "none" },
    alignItems: "center",
    flexShrink: 0,
    gap: space.s0_5,
    paddingInlineStart: space.s0_5,
    paddingInlineEnd: space.s2,
  },
  actions: { display: "flex", alignItems: "center", gap: space.s0_5 },
  body: {
    minWidth: 0,
    paddingInlineStart: `calc(var(--icon-md) + ${space.s2})`,
    paddingBlock: space.s1_5,
  },
  path: {
    userSelect: "text",
    display: "block",
    marginBlockEnd: space.s1_5,
    color: color.foregroundFaint,
  },
});

type Text = string | ActivityValue;
type Tone = "default" | "warning" | "danger";
type FrameProps = Omit<ComponentPropsWithoutRef<"div">, "children">;

interface Heading {
  icon: IconGlyph;
  label: Text;
  detail?: Text;
  /** It is going on. */
  active?: boolean;
  status?: ReactNode;
  tone?: Tone;
  /** Commands on it, shown on approach. */
  actions?: ReactNode;
  /** What stays in view at its end, such as the way to stop it. */
  controls?: ReactNode;
  summaryId?: string;
}

export type ActivityLineProps = FrameProps &
  Heading & {
    notice?: ReactNode;
    children?: ReactNode;
  } & (
    | { open: boolean; onOpenChange(open: boolean): void }
    | { open?: never; onOpenChange?: never }
  );

export interface ActivityLinkProps extends FrameProps {
  icon: IconGlyph;
  label: string;
  note?: string;
  active?: boolean;
  status?: ReactNode;
  current?: boolean;
  /** Commands on it, shown on approach and while its page is open. */
  actions?: ReactNode;
  onOpen(origin: HTMLElement): void;
}

const text = (part: Text) => (typeof part === "string" ? part : part.value);
const pathOf = (part?: Text) =>
  typeof part === "object" && part.kind === "path" ? part.value : undefined;
const clipped = (row: Element) =>
  Array.from(row.querySelectorAll("span,bdi")).some(
    (el) =>
      el.scrollWidth > el.clientWidth &&
      getComputedStyle(el).textOverflow === "ellipsis",
  );

function leaveToLine(controls: HTMLElement | null) {
  if (!controls) return;
  const line = controls.parentElement?.querySelector<HTMLElement>(
    '[data-slot="activity-trigger"]',
  );
  return () => void handoffFocus(controls, line);
}

type Destination = Pick<ActivityLinkProps, "current" | "note" | "onOpen">;

type Words = Pick<Heading, "label" | "detail" | "active" | "status" | "tone">;

/**
 * Writes words from their start. Those that they replace stand until they are written over, so
 * that a line at work is never empty, and what follows them glides to the new end.
 */
function write(
  words: HTMLElement,
  replaced: HTMLElement | null,
  onEnd: () => void,
) {
  const place = words.parentElement!;
  const to = words.getBoundingClientRect().width;
  let from = to;
  if (replaced) {
    // They can have been cut short, so ask what the line has room for.
    place.style.width = `${replaced.getBoundingClientRect().width}px`;
    from = place.getBoundingClientRect().width;
    place.style.width = "";
  }
  const across = Math.max(from, to);
  const edge = 24;
  const timing = themeTiming("slow");
  const front = (behind: string, ahead: string) => {
    const image = `linear-gradient(90deg, ${behind} ${across}px, ${ahead} ${across + edge}px)`;
    const size = `${across * 2 + edge}px 100%`;
    return {
      maskImage: [image, image],
      maskSize: [size, size],
      maskPosition: [`${-across - edge}px 0`, "0 0"],
    };
  };
  const before = `${from}px`;
  const after = `${to}px`;
  const animations = [
    words.animate(
      {
        ...front("#000", "transparent"),
        width: [after, after],
        flexShrink: ["0", "0"],
      },
      timing,
    ),
  ];
  if (replaced) {
    animations.push(
      replaced.animate(
        {
          ...front("transparent", "#000"),
          width: [before, before],
          clipPath: ["inset(0)", `inset(0 ${Math.max(0, from - to)}px 0 0)`],
        },
        { ...timing, fill: "forwards" },
      ),
      place.animate({ width: [before, after] }, timing),
    );
  }
  animations[0]!.onfinish = onEnd;
  return () => {
    for (const animation of animations) {
      animation.cancel();
    }
  };
}

function useWriting(line: string, words: Words) {
  const still = useMotionDisabled();
  const wordsRef = useRef<HTMLSpanElement>(null);
  const replacedRef = useRef<HTMLSpanElement>(null);
  const shown = useRef({ line, words });
  // The words came in just now, on a line at work or in place of others.
  const [writing, setWriting] = useState<{
    replaced?: { line: string; words: Words };
  } | null>(words.active ? {} : null);
  useLayoutEffect(() => {
    const replaced = shown.current;
    shown.current = { line, words };
    if (replaced.line !== line) setWriting({ replaced });
  });
  useLayoutEffect(() => {
    if (!writing || still) return;
    return write(wordsRef.current!, replacedRef.current, () =>
      setWriting(null),
    );
  }, [writing, still]);
  return {
    wordsRef,
    replacedRef,
    replaced: still ? undefined : writing?.replaced,
  };
}

// Lines that take over from one another keep the light moving evenly.
function inStep(words: HTMLElement | null) {
  for (const light of words?.getAnimations({ subtree: true }) ?? []) {
    light.startTime = 0;
  }
}

function LineWords({
  label,
  detail,
  active,
  status,
  tone = "default",
  wrap,
  pathRef,
}: Words & { wrap?: boolean; pathRef?: Ref<HTMLSpanElement> }) {
  const isLit = !useMotionDisabled() && active;
  const isSeen = useContentVisible();
  return (
    <>
      <span
        ref={isLit && isSeen ? inStep : undefined}
        data-active={active || undefined}
        {...stylex.props(
          styles.subject,
          active && styles.active,
          isLit && styles.light,
          isLit && !isSeen && styles.lightAtRest,
        )}
      >
        <span
          data-slot="activity-label"
          {...stylex.props(styles.phrase, !!detail && styles.verb)}
        >
          <ActivityText value={label} styles={styles.full} wrap={wrap} />
        </span>
        {detail && (
          <span
            {...stylex.props(styles.phrase, !pathOf(detail) && styles.detail)}
          >
            <ActivityText value={detail} ref={pathRef} styles={styles.full} />
          </span>
        )}
      </span>
      {status != null && (
        <span
          {...stylex.props(styles.status, tone !== "default" && toneInk[tone])}
        >
          {status}
        </span>
      )}
    </>
  );
}

function ActivityHeader({
  icon,
  label,
  detail,
  active = false,
  status,
  actions,
  controls,
  tone = "default",
  summaryId,
  expanded,
  link,
  pathRef,
}: Heading & {
  expanded?: boolean;
  link?: Destination;
  pathRef?: Ref<HTMLSpanElement>;
}) {
  const full = [text(label), detail && text(detail), link?.note]
    .filter(Boolean)
    .join(" ");
  const line = [text(label), detail && text(detail)].join(" ");
  const heading = { label, detail, active, status, tone };
  const { wordsRef, replacedRef, replaced } = useWriting(line, heading);
  const words = (
    <>
      <span
        aria-hidden
        data-slot="activity-mark"
        {...stylex.props(styles.mark, activityLine.focusMark, toneInk[tone])}
      >
        <Icon glyph={icon} />
      </span>
      <span {...stylex.props(styles.place)}>
        {replaced && (
          <span
            key={replaced.line}
            ref={replacedRef}
            aria-hidden
            {...stylex.props(styles.words, styles.replaced)}
          >
            <LineWords {...replaced.words} />
          </span>
        )}
        <span key={line} ref={wordsRef} {...stylex.props(styles.words)}>
          <LineWords
            {...heading}
            wrap={expanded && !pathOf(detail)}
            pathRef={pathRef}
          />
        </span>
      </span>
      {link ? (
        <>
          <span {...stylex.props(styles.note, vocab.truncate)}>
            {link.note}
          </span>
          <span
            aria-hidden
            data-on-approach=""
            {...stylex.props(
              styles.side,
              !link.current && actionVisibility.shown,
            )}
          >
            <Icon glyph={PanelRight} />
          </span>
        </>
      ) : (
        expanded !== undefined && (
          <Disclosure.Indicator {...stylex.props(styles.fold)} />
        )
      )}
    </>
  );
  const props = {
    id: summaryId,
    "data-slot": "activity-trigger",
    ...stylex.props(
      styles.trigger,
      controlStyles.ringless,
      type.uiMd,
      activityLine.row,
    ),
  };
  return (
    <div
      data-slot="activity-header"
      data-approach=""
      {...stylex.props(styles.header, link?.current && styles.current)}
    >
      <Tooltip canOpen={clipped}>
        {link ? (
          <ButtonPrimitive
            {...props}
            aria-current={link.current || undefined}
            onClick={({ currentTarget }) => link.onOpen(currentTarget)}
          >
            {words}
          </ButtonPrimitive>
        ) : expanded !== undefined ? (
          <Disclosure.Trigger render={<ButtonPrimitive />} {...props}>
            {words}
          </Disclosure.Trigger>
        ) : (
          <div {...props} data-copyable="" tabIndex={-1}>
            {words}
          </div>
        )}
        <Tooltip.Content placement="top start">
          <span aria-hidden dir="auto">
            {full}
          </span>
        </Tooltip.Content>
      </Tooltip>
      {(actions || controls) && (
        <div
          ref={leaveToLine}
          data-focus-inset=""
          {...stylex.props(styles.end)}
        >
          {actions && (
            <div
              data-on-approach=""
              {...stylex.props(
                styles.actions,
                !link?.current && actionVisibility.shown,
              )}
            >
              {actions}
            </div>
          )}
          {controls}
        </div>
      )}
    </div>
  );
}

function ActivityBody({
  open,
  children,
}: {
  open: boolean;
  children: ReactNode;
}) {
  const [revealed, setRevealed] = useState(open);
  if (open && !revealed) setRevealed(true);
  return revealed ? (
    <ContentVisibility visible={open}>{children}</ContentVisibility>
  ) : null;
}

export function ActivityLine({
  icon,
  label,
  detail,
  active,
  tone = "default",
  status,
  actions,
  controls,
  summaryId,
  notice,
  open: controlled,
  onOpenChange,
  children,
  className,
  ...props
}: ActivityLineProps) {
  const ownId = useId();
  const id = summaryId ?? ownId;
  const [local, setLocal] = useState(false);
  const expandable = children != null && typeof children !== "boolean";
  const open = expandable && (controlled ?? local);
  const { pathRef, expandedPath } = useClippedPath(
    open ? pathOf(detail) : undefined,
  );
  return (
    <Disclosure
      {...props}
      open={open}
      onOpenChange={onOpenChange ?? setLocal}
      disabled={!expandable}
      data-slot="activity"
      data-tone={tone}
      className={clsx(stylex.props(vocab.min).className, className)}
    >
      <ActivityHeader
        icon={icon}
        label={label}
        detail={detail}
        active={active}
        tone={tone}
        status={status}
        actions={actions}
        controls={controls}
        summaryId={id}
        expanded={expandable ? open : undefined}
        pathRef={pathRef}
      />
      {notice && <SurfaceContext value>{notice}</SurfaceContext>}
      {expandable && (
        <Disclosure.Content
          keepMounted
          inert={!open}
          aria-hidden={!open || undefined}
          role="region"
          aria-labelledby={id}
        >
          <div {...stylex.props(styles.body)}>
            <ActivityBody open={open}>
              {expandedPath && (
                <ActivityText
                  value={{ kind: "path", value: expandedPath }}
                  styles={styles.path}
                  wrap
                />
              )}
              {children}
            </ActivityBody>
          </div>
        </Disclosure.Content>
      )}
    </Disclosure>
  );
}

export function ActivityLink({
  icon,
  label,
  note,
  active,
  current,
  actions,
  status,
  onOpen,
  ...props
}: ActivityLinkProps) {
  return (
    <div
      {...props}
      data-slot="activity-link"
      className={clsx(stylex.props(vocab.min).className, props.className)}
    >
      <ActivityHeader
        icon={icon}
        label={label}
        active={active}
        status={status}
        actions={actions}
        link={{ note, current, onOpen }}
      />
    </div>
  );
}
