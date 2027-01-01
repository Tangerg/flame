import * as stylex from "@stylexjs/stylex";
import {
  type ClockPrecision,
  formatClock,
  formatDay,
  formatFullMoment,
  formatMoment,
  formatRelative,
} from "../date-time";
import { useNow } from "../now";

const styles = stylex.create({
  time: { fontVariantNumeric: "tabular-nums" },
});

type Variant = "moment" | "clock" | "day" | "relative";

function shortTime(
  variant: Variant,
  locale: string,
  date: Date,
  now: number,
  precision: ClockPrecision,
) {
  switch (variant) {
    case "moment":
      return formatMoment(locale, date, now, precision);
    case "clock":
      return formatClock(locale, date, precision);
    case "day":
      return formatDay(locale, date, now);
    case "relative":
      return formatRelative(locale, date, now);
  }
}

export interface RecordTimeProps {
  at: string;
  locale: string;
  variant?: Variant;
  precision?: ClockPrecision;
}

export function RecordTime({
  at,
  locale,
  variant = "moment",
  precision = "minute",
}: RecordTimeProps) {
  const now = useNow(variant === "relative" ? "minute" : "day");
  const date = new Date(at);
  if (!/^\d{4}-\d\d-\d\dT/.test(at) || !Number.isFinite(date.getTime())) {
    return <bdi>{at}</bdi>;
  }
  const short = shortTime(variant, locale, date, now, precision);
  const full = formatFullMoment(locale, date, precision);
  return (
    <time
      dateTime={at}
      title={short === full ? undefined : full}
      {...stylex.props(styles.time)}
    >
      {short}
    </time>
  );
}
