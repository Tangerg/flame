import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
  type ReactNode,
} from "react";
import { flushSync } from "react-dom";
import { activityLine } from "./activity-line";
import { ButtonPrimitive } from "../basic/button-primitive";
import { ContentVisibility } from "../content-visibility";
import { Icon } from "../basic/font-scale";
import { registerReadingFold } from "./reading-fold";
import { selectionDurationMs, useMotionDisabled } from "../selection-motion";
import { color, motion, space, type } from "../tokens.stylex";
import { unfold } from "./unfold";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  trigger: {
    display: "flex",
    width: "fit-content",
    maxWidth: "100%",
    alignItems: "center",
    gap: space.s1,
    paddingBlock: space.s0_5,
    paddingInline: 0,
    textAlign: "start",
    color: { default: color.muted, ":hover": color.foreground },
    borderWidth: 0,
    backgroundColor: "transparent",
  },
  chevron: {
    flexShrink: 0,
    color: color.foregroundFaint,
    transitionProperty: "rotate",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  folded: { rotate: "-90deg" },
  closed: { height: 0, overflowY: "clip" },
  steps: { position: "relative", display: "flow-root" },
});

export interface ActivityFoldProps extends Omit<
  ComponentPropsWithoutRef<"div">,
  "children"
> {
  /** The line the steps go behind. Several folds can share the line of the first. */
  label?: string;
  open: boolean;
  onOpenChange(open: boolean): void;
  /** Opens at once, for a passage in it that is about to be shown. */
  reveal?: boolean;
  /** Keeps closed steps where a search finds them. */
  searchable?: boolean;
  children?: ReactNode;
}

interface Resize {
  box: HTMLElement;
  open: boolean;
  /** How much of the steps a line covers that was put in front of them just now. */
  covered: number;
  running: readonly Animation[];
}

const READER = '[data-slot="reading-list"] > [tabindex]';

// The steps stand still before the reader while what is above and below them closes in.
// Which side moves depends on the room that is left to scroll. Only the part in view
// takes time, so a long passage closes as fast as a short one.
function resize({ box, open, covered, running }: Resize): Animation[] {
  const steps = box.firstElementChild as HTMLElement;
  const full = steps.getBoundingClientRect().height;
  const shown = running.length > 0 ? box.getBoundingClientRect().height : null;
  const offset = parseFloat(getComputedStyle(steps).top) || 0;
  for (const animation of running) {
    animation.cancel();
  }

  const { top } = box.getBoundingClientRect();
  const reader = box.closest<HTMLElement>(READER);
  const page = box.ownerDocument.documentElement;
  const view = reader?.getBoundingClientRect() ?? {
    top: 0,
    bottom: page.clientHeight,
  };
  const easing = getComputedStyle(box).getPropertyValue("--ease-state").trim();
  const clip = { overflowY: ["clip", "clip"] };

  if (open) {
    const height = Math.min(full, view.bottom - top);
    const from = shown ?? 0;
    if (height <= from) return [];
    const timing = { duration: selectionDurationMs("med"), easing };
    return [
      box.animate({ height: [`${from}px`, `${height}px`], ...clip }, timing),
      steps.animate({ top: [`${offset}px`, "0px"] }, timing),
    ];
  }

  const height = shown ?? full - covered;
  const cut = Math.max(0, view.top - top);
  const seen = Math.min(height, view.bottom - top) - cut;
  if (seen <= 1) return [];
  const below =
    reader && !reader.closest("[data-fills-below]")
      ? reader.scrollHeight - reader.clientHeight - reader.scrollTop
      : seen;
  const room = Math.max(0, below - (height - cut - seen));
  const travel = reader ? Math.max(0, reader.scrollTop - cut) : 0;
  const start = offset - covered - cut;
  const stops = [0, room, room + travel, seen].filter(
    (stop, index) => index === 0 || stop <= seen,
  );
  const timing = {
    duration: selectionDurationMs(seen > 240 ? "slow" : "med"),
    easing,
  };
  return [
    box.animate({ height: [`${seen}px`, "0px"], ...clip }, timing),
    steps.animate(
      stops.map((stop) => ({
        offset: stop / seen,
        top: `${start - Math.min(Math.max(0, stop - room), travel)}px`,
      })),
      timing,
    ),
  ];
}

/** Puts the steps that led somewhere behind one line, and what they led to right below it. */
export function ActivityFold({
  label,
  open,
  onOpenChange,
  reveal = false,
  searchable = false,
  children,
  className,
  ...props
}: ActivityFoldProps) {
  const id = useId();
  const box = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const shown = open || reveal;
  const labelled = label !== undefined;
  const [mounted, setMounted] = useState(shown);
  if ((shown || searchable) && !mounted) setMounted(true);

  const still = useMotionDisabled();
  const drawn = useRef({ shown, labelled });
  const running = useRef<readonly Animation[]>([]);
  const atOnce = useRef(false);
  useLayoutEffect(() => {
    const last = drawn.current;
    drawn.current = { shown, labelled };
    if (!box.current) return;
    const line = !last.labelled && trigger.current;
    if (last.shown === shown) {
      // The line comes in above steps that stay open for the reader who is among them.
      if (!line) return;
      const reader = line.closest<HTMLElement>(READER);
      if (
        reader &&
        line.getBoundingClientRect().top < reader.getBoundingClientRect().top
      ) {
        reader.scrollBy({ top: line.offsetHeight, behavior: "instant" });
      } else if (!still) {
        unfold(line);
      }
      return;
    }
    const moving = running.current.filter(
      ({ playState }) => playState === "running",
    );
    if (still || reveal || atOnce.current) {
      for (const animation of moving) {
        animation.cancel();
      }
      running.current = [];
      return;
    }
    running.current = resize({
      box: box.current,
      open: shown,
      covered: line ? line.offsetHeight : 0,
      running: moving,
    });
  }, [shown, labelled, reveal, still]);

  useLayoutEffect(() => {
    if (!box.current) return;
    return registerReadingFold(box.current, () => {
      for (const animation of running.current) {
        animation.cancel();
      }
      if (shown) return;
      atOnce.current = true;
      flushSync(() => onOpenChange(true));
      atOnce.current = false;
    });
  }, [shown, onOpenChange]);

  return (
    <div
      {...props}
      data-slot="activity-fold"
      className={clsx(stylex.props(vocab.min).className, className)}
    >
      {labelled && (
        <ButtonPrimitive
          ref={trigger}
          data-slot="activity-trigger"
          data-chrome-focus=""
          aria-expanded={shown}
          aria-controls={id}
          onClick={() => onOpenChange(!shown)}
          {...stylex.props(styles.trigger, type.uiMd, activityLine.row)}
        >
          <span {...stylex.props(activityLine.focusMark)}>{label}</span>
          <Icon
            glyph={ChevronDown}
            size="xs"
            {...stylex.props(styles.chevron, !shown && styles.folded)}
          />
        </ButtonPrimitive>
      )}
      <div
        ref={box}
        id={id}
        data-slot="activity-fold-steps"
        inert={!shown && !searchable}
        aria-hidden={!shown || undefined}
        onFocusCapture={shown ? undefined : () => onOpenChange(true)}
        {...stylex.props(!shown && styles.closed)}
      >
        <div {...stylex.props(styles.steps)}>
          {mounted && (
            <ContentVisibility visible={shown}>{children}</ContentVisibility>
          )}
        </div>
      </div>
    </div>
  );
}
