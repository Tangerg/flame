import { ChevronLeft, ChevronRight } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type Ref,
} from "react";
import { Announcement } from "../basic/announcement";
import { Icon } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { Select, type SelectOption, type SelectSearch } from "../basic/select";
import { color, radius, space, surface, type } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  stepper: {
    "--ghost-hang": { ":first-child": "inherit" },
    "--ghost-hang-end": { ":last-child": "inherit" },
    display: "flex",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s0_5,
    fontVariantNumeric: "tabular-nums",
  },
  items: { minWidth: 0, gap: space.s1 },
  choice: { flex: 1, marginInlineEnd: space.s1 },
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

export function StepButton({
  label,
  previous,
  disabled,
  onStep,
}: {
  label: string;
  previous?: boolean;
  disabled?: boolean;
  onStep?: () => void;
}) {
  return (
    <Tooltip.Button
      aria-label={label}
      variant="ghost"
      size="sm"
      isIconOnly
      disabled={disabled || !onStep}
      focusableWhenDisabled={!disabled}
      onClick={onStep}
    >
      <Icon glyph={previous ? ChevronLeft : ChevronRight} />
    </Tooltip.Button>
  );
}

export function ItemStepper({
  ref,
  items,
  value,
  onValueChange,
  labels,
  search,
}: {
  ref?: Ref<HTMLButtonElement>;
  items: readonly Pick<SelectOption<string>, "value" | "label" | "keywords">[];
  value: string;
  onValueChange(value: string): void;
  labels: { current: string; previous: string; next: string };
  search: SelectSearch;
}) {
  const index = items.findIndex((item) => item.value === value);
  function step(to: number) {
    const item = items[to];
    return index >= 0 && item ? () => onValueChange(item.value) : undefined;
  }
  return (
    <div
      role="group"
      aria-label={labels.current}
      {...stylex.props(styles.stepper, styles.items)}
    >
      <Select
        ref={ref}
        aria-label={labels.current}
        options={items}
        value={value}
        search={search}
        onValueChange={onValueChange}
        {...stylex.props(styles.choice)}
      />
      {items.length > 1 && (
        <>
          <StepButton
            previous
            label={labels.previous}
            onStep={step(index - 1)}
          />
          <StepButton label={labels.next} onStep={step(index + 1)} />
          <Announcement>{items[index]?.label}</Announcement>
        </>
      )}
    </div>
  );
}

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
    if (event.key === "Enter") {
      go();
    } else if (event.key === "Escape") {
      setTyped(undefined);
    } else {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
  }

  return (
    <div
      role="group"
      aria-label={labels.page}
      {...stylex.props(styles.stepper, type.uiSm)}
      style={{ "--page-digits": String(pages).length } as CSSProperties}
    >
      <StepButton
        previous
        label={labels.previous}
        onStep={page > 1 ? () => onPageChange(page - 1) : undefined}
      />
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
      <StepButton
        label={labels.next}
        onStep={page < pages ? () => onPageChange(page + 1) : undefined}
      />
    </div>
  );
}
