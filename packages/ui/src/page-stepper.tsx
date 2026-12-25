import { ChevronLeft, ChevronRight } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useState, type CSSProperties, type KeyboardEvent } from "react";
import { Icon } from "./font-scale";
import { isImeKey } from "./keyboard";
import { color, radius, space, surface, type } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  stepper: {
    display: "flex",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s0_5,
    fontVariantNumeric: "tabular-nums",
  },
  page: {
    boxSizing: "content-box",
    width: "calc(var(--page-digits) * 1ch)",
    height: "var(--control-height-sm)",
    padding: 0,
    paddingInline: space.s2,
    borderWidth: 0,
    borderRadius: radius.sm,
    backgroundColor: {
      default: surface.default,
      ":hover": {
        default: null,
        "@media (hover: hover)": surface.defaultHover,
      },
    },
    color: "inherit",
    fontFamily: "inherit",
    fontSize: "inherit",
    fontVariantNumeric: "inherit",
    textAlign: "center",
  },
  total: {
    paddingInline: space.s1,
    color: color.muted,
    whiteSpace: "nowrap",
  },
});

/** Turns the pages of a document one at a time, or goes to the one that is typed. */
export function PageStepper({
  page,
  pages,
  onPageChange,
  labels,
}: {
  /** Counted from 1. */
  page: number;
  pages: number;
  onPageChange(page: number): void;
  labels: { page: string; previous: string; next: string };
}) {
  const [typed, setTyped] = useState<string>();
  if (pages < 2) return null;

  function go() {
    const wanted = Number(typed);
    setTyped(undefined);
    if (!typed || !Number.isInteger(wanted)) return;
    const next = Math.min(Math.max(wanted, 1), pages);
    if (next !== page) onPageChange(next);
  }

  function answerKey(event: KeyboardEvent) {
    if (typed === undefined || isImeKey(event.nativeEvent)) return;
    if (event.key === "Enter") go();
    else if (event.key === "Escape") setTyped(undefined);
    else return;
    event.preventDefault();
    event.stopPropagation();
  }

  const turn = (to: number, label: string, glyph: typeof ChevronLeft) => (
    <Tooltip.Button
      aria-label={label}
      variant="ghost"
      size="sm"
      isIconOnly
      disabled={to < 1 || to > pages}
      focusableWhenDisabled
      onClick={() => onPageChange(to)}
    >
      <Icon glyph={glyph} />
    </Tooltip.Button>
  );

  return (
    <div
      role="group"
      aria-label={labels.page}
      {...stylex.props(styles.stepper, type.uiSm)}
      style={{ "--page-digits": String(pages).length } as CSSProperties}
    >
      {turn(page - 1, labels.previous, ChevronLeft)}
      <input
        type="text"
        inputMode="numeric"
        autoComplete="off"
        aria-label={labels.page}
        value={typed ?? page}
        onFocus={(event) => event.target.select()}
        onChange={(event) => setTyped(event.target.value)}
        onBlur={go}
        onKeyDown={answerKey}
        {...stylex.props(styles.page)}
      />
      <span {...stylex.props(styles.total)}>/ {pages}</span>
      {turn(page + 1, labels.next, ChevronRight)}
    </div>
  );
}
