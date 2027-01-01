import { ChevronDown, ChevronUp, Search, X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef, Ref } from "react";
import { FLOATING_SURFACE } from "../control-surface";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { Spinner } from "../basic/spinner";
import { color, motion, radius, space, type } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const appear = stylex.keyframes({
  from: { opacity: 0, translate: `0 calc(-1 * ${space.s1})` },
});

const styles = stylex.create({
  bar: {
    display: "flex",
    alignItems: "center",
    gap: space.s0_5,
    boxSizing: "border-box",
    width: "20rem",
    maxWidth: "100%",
    paddingBlock: space.s1,
    paddingInlineStart: space.s3,
    paddingInlineEnd: space.s1,
    borderRadius: radius.floatingPanel,
    outline: {
      default: "none",
      ":has(> input:focus-visible)": "var(--focus-ring)",
    },
    outlineOffset: "var(--focus-inset-offset)",
    animationName: appear,
    animationDuration: motion.fast,
    animationTimingFunction: motion.easeOut,
  },
  icon: { color: color.muted },
  input: {
    flex: 1,
    minWidth: 0,
    height: "var(--control-height-sm)",
    paddingInline: space.s1_5,
    color: {
      default: color.foreground,
      "::placeholder": color.muted,
      ":is([aria-invalid=true])": color.dangerSoftForeground,
    },
    outline: "none",
  },
  count: {
    textOverflow: "ellipsis",
    flexShrink: 0,
    maxWidth: "40%",
    overflow: "hidden",
    paddingInline: space.s1,
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
    whiteSpace: "nowrap",
  },
});

/** The text field of a floating bar, which has no box besides the bar itself. */
export function BarField({
  glyph,
  ...input
}: Omit<ComponentPropsWithRef<"input">, "className" | "style"> & {
  glyph: IconGlyph;
}) {
  return (
    <>
      <Icon glyph={glyph} {...stylex.props(styles.icon)} />
      <input
        type="text"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        placeholder={input["aria-label"]}
        {...input}
        {...stylex.props(styles.input, type.uiMd)}
      />
    </>
  );
}

type FindNavigation = {
  pending?: never;
  onMove(direction: "previous" | "next"): void;
};

export type FindBarProps = {
  ref?: Ref<HTMLDivElement>;
  inputRef?: Ref<HTMLInputElement>;
  labels: { find: string; previous?: string; next: string; close: string };
  query: string;
  onQueryChange(query: string): void;
  /** Up where the latest match is the last one, and the first to be found. */
  enterLeads?: "up" | "down";
  onClose(): void;
} & (
  | {
      pending: string;
      onMove?: never;
      current?: never;
      total?: never;
      status?: never;
    }
  | (FindNavigation & { current: number; total: number; status?: never })
  | (FindNavigation & { status: string; current?: never; total?: never })
);

/** The bar that an element of it is in. */
export function closestFindBar(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[data-slot="find-bar"]');
}

/** Place in a toolbar or over a corner where matches stay visible. */
export function FindBar({
  ref,
  inputRef,
  labels,
  query,
  onQueryChange,
  enterLeads = "down",
  current,
  total,
  status,
  pending,
  onMove,
  onClose,
}: FindBarProps) {
  const move = !query || total === 0 ? undefined : onMove;
  const leadsUp = enterLeads === "up";
  return (
    <div
      ref={ref}
      role="search"
      aria-label={labels.find}
      data-slot="find-bar"
      onKeyDown={(event) => {
        if (
          event.defaultPrevented ||
          event.key !== "Escape" ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        onClose();
      }}
      {...stylex.props(FLOATING_SURFACE.face, styles.bar)}
    >
      <BarField
        ref={inputRef}
        glyph={Search}
        enterKeyHint="search"
        aria-label={labels.find}
        value={query}
        onChange={(event) => onQueryChange(event.target.value)}
        onKeyDown={(event) => {
          if (
            event.defaultPrevented ||
            event.key !== "Enter" ||
            isImeKey(event.nativeEvent)
          ) {
            return;
          }
          event.preventDefault();
          const isUp = event.shiftKey ? !leadsUp : leadsUp;
          move?.(isUp && labels.previous ? "previous" : "next");
        }}
      />
      <span
        role="status"
        title={status || undefined}
        {...stylex.props(styles.count, type.uiSm)}
      >
        {pending !== undefined ? (
          <Spinner aria-label={pending} />
        ) : (
          query && (status ?? `${current}/${total}`)
        )}
      </span>
      {labels.previous && (
        <Tooltip.Button
          aria-label={labels.previous}
          shortcut={leadsUp ? "⏎" : "⇧⏎"}
          variant="ghost"
          size="sm"
          isIconOnly
          disabled={!move}
          focusableWhenDisabled
          onClick={() => move?.("previous")}
        >
          <Icon glyph={ChevronUp} />
        </Tooltip.Button>
      )}
      <Tooltip.Button
        aria-label={labels.next}
        shortcut={leadsUp ? "⇧⏎" : "⏎"}
        variant="ghost"
        size="sm"
        isIconOnly
        disabled={!move}
        focusableWhenDisabled
        onClick={() => move?.("next")}
      >
        <Icon glyph={ChevronDown} />
      </Tooltip.Button>
      <Tooltip.Button
        aria-label={labels.close}
        shortcut="Esc"
        variant="ghost"
        size="sm"
        isIconOnly
        onClick={onClose}
      >
        <Icon glyph={X} />
      </Tooltip.Button>
    </div>
  );
}
