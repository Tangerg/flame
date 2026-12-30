import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { Popover } from "../basic/popover";
import { Meter } from "../basic/progress-bar";
import { Tooltip } from "../basic/tooltip";
import { gap, vocab } from "../vocabulary";

const styles = stylex.create({
  panel: {
    width: "min(18rem, var(--available-width))",
    maxHeight: "var(--available-height)",
    overflowY: "auto",
    overflowWrap: "anywhere",
  },
  dial: { width: "var(--icon-md)", height: "var(--icon-md)" },
});

const RADIUS = 4.5;

function sector(ratio: number) {
  const angle = ratio * 2 * Math.PI;
  const x = 8 + RADIUS * Math.sin(angle);
  const y = 8 - RADIUS * Math.cos(angle);
  return `M8 8 V${8 - RADIUS} A${RADIUS} ${RADIUS} 0 ${ratio > 0.5 ? 1 : 0} 1 ${x} ${y} Z`;
}

export interface CapacityButtonProps {
  label: string;
  value: number;
  max: number;
  locale: Intl.LocalesArgument;
  formatDetail(value: number, max: number): string;
}

export function CapacityButton({
  label,
  value,
  max,
  locale,
  formatDetail,
}: CapacityButtonProps) {
  const description = useId();
  if (!Number.isFinite(value) || !Number.isFinite(max) || max <= 0) return null;
  const used = Math.max(0, Math.min(max, value));
  const ratio = used / max;
  const percent = new Intl.NumberFormat(locale, { style: "percent" }).format(
    ratio,
  );
  return (
    <Popover>
      <Tooltip.Button
        aria-label={`${label} ${percent}`}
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
      <Popover.Content
        placement="top end"
        aria-label={label}
        aria-describedby={description}
      >
        <Popover.Dialog {...stylex.props(styles.panel, vocab.column, gap.s2)}>
          <Meter label={label} value={used} max={max} locale={locale} />
          <span id={description} {...stylex.props(vocab.muted, vocab.figures)}>
            {formatDetail(used, max)}
          </span>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
