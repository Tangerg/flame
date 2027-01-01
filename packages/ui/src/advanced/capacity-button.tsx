import * as stylex from "@stylexjs/stylex";
import { useId, useRef, type ReactNode } from "react";
import {
  Popover,
  type PopoverContentProps,
  type PopoverProps,
} from "../basic/popover";
import { Meter } from "../basic/progress-bar";
import { Tooltip } from "../basic/tooltip";
import { gap, vocab } from "../vocabulary";

const styles = stylex.create({
  panel: { width: "20rem", overflowWrap: "anywhere" },
  dial: { width: "var(--icon-md)", height: "var(--icon-md)" },
});

const RADIUS = 4.5;

function sector(ratio: number) {
  const angle = ratio * 2 * Math.PI;
  const x = 8 + RADIUS * Math.sin(angle);
  const y = 8 - RADIUS * Math.cos(angle);
  return `M8 8 V${8 - RADIUS} A${RADIUS} ${RADIUS} 0 ${ratio > 0.5 ? 1 : 0} 1 ${x} ${y} Z`;
}

export interface CapacityButtonProps
  extends
    Pick<PopoverProps, "open" | "onOpenChange" | "onOpenChangeComplete">,
    Pick<PopoverContentProps, "finalFocus"> {
  label: string;
  value: number;
  /** Absent while nobody knows the whole. */
  max?: number;
  /** The value at which something happens. */
  turnsAt?: number;
  locale: Intl.LocalesArgument;
  /** The exact amounts, and what happens at `turnsAt`. */
  detail: ReactNode;
  /** What the amount consists of, or what can be done about it. */
  children?: ReactNode;
}

/** Shows from a toolbar how much of a limited resource is taken. */
export function CapacityButton({
  label,
  value,
  max,
  turnsAt,
  locale,
  detail,
  finalFocus,
  children,
  ...popover
}: CapacityButtonProps) {
  const description = useId();
  const panel = useRef<HTMLDivElement>(null);
  const ratio = max ? Math.max(0, Math.min(1, value / max)) : 0;
  const percent = new Intl.NumberFormat(locale, { style: "percent" }).format(
    ratio,
  );
  return (
    <Popover {...popover}>
      <Popover.Trigger>
        <Tooltip.Button
          aria-label={max ? `${label} ${percent}` : label}
          variant="ghost"
          isIconOnly
          {...stylex.props(vocab.hold)}
        >
          <svg
            aria-hidden="true"
            viewBox="0 0 16 16"
            fill="currentColor"
            {...stylex.props(styles.dial)}
          >
            <circle
              cx="8"
              cy="8"
              r="6.5"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.25"
            />
            {ratio === 1 ? (
              <circle cx="8" cy="8" r={RADIUS} />
            ) : ratio > 0 ? (
              <path d={sector(ratio)} />
            ) : null}
          </svg>
        </Tooltip.Button>
      </Popover.Trigger>
      <Popover.Content
        ref={panel}
        initialFocus={panel}
        placement="top end"
        aria-label={label}
        aria-describedby={description}
        finalFocus={finalFocus}
      >
        <Popover.Dialog {...stylex.props(styles.panel, vocab.column, gap.s4)}>
          <div {...stylex.props(vocab.column, gap.s2)}>
            {max ? (
              <Meter
                label={label}
                value={ratio * max}
                max={max}
                turnsAt={turnsAt}
                locale={locale}
              />
            ) : (
              <span {...stylex.props(vocab.strong)}>{label}</span>
            )}
            <div id={description} {...stylex.props(vocab.muted, vocab.figures)}>
              {detail}
            </div>
          </div>
          {children}
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
