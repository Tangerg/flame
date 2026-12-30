import * as stylex from "@stylexjs/stylex";
import {
  type ClockPrecision,
  formatClock,
  formatDay,
  formatFullMoment,
  formatMoment,
  formatRelative,
} from "../date-time";

const styles = stylex.create({
  time: { fontVariantNumeric: "tabular-nums" },
});

const formats = {
  moment: formatMoment,
  clock: formatClock,
  day: formatDay,
  relative: formatRelative,
};

export interface RecordTimeProps {
  at: string;
  locale: string;
  variant?: keyof typeof formats;
  precision?: ClockPrecision;
}

export function RecordTime({
  at,
  locale,
  variant = "moment",
  precision = "minute",
}: RecordTimeProps) {
  const date = new Date(at);
  if (!/^\d{4}-\d\d-\d\dT/.test(at) || !Number.isFinite(date.getTime()))
    return <bdi>{at}</bdi>;
  const short = formats[variant](locale, date, precision);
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
