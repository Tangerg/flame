import * as stylex from "@stylexjs/stylex";
import { FormGroup } from "./form";
import { ToggleButton, ToggleButtonGroup } from "./toggle-button";
import { space } from "./tokens.stylex";

const styles = stylex.create({
  week: {
    containerType: "inline-size",
    maxWidth: "26rem",
    width: "100%",
  },
  days: {
    display: "grid",
    width: "100%",
    gridTemplateColumns: {
      default: "repeat(7, minmax(0, 1fr))",
      "@container (width < 16rem)": "repeat(4, minmax(0, 1fr))",
    },
    gap: space.s1,
  },
  day: {
    width: "100%",
    paddingInline: 0,
  },
});

/** Uses the same Sunday-based numbering in every time zone. */
export function formatWeekday(
  locale: string,
  day: number,
  weekday: "short" | "long",
) {
  return new Intl.DateTimeFormat(locale, { weekday, timeZone: "UTC" }).format(
    Date.UTC(2026, 7, 2 + day),
  );
}

export interface WeekdayFieldProps {
  label: string;
  locale: string;
  value: readonly number[];
  onValueChange(days: number[]): void;
  disabled?: boolean;
}

/** Orders days for the locale and keeps at least one selected. */
export function WeekdayField({
  label,
  locale,
  value,
  onValueChange,
  disabled,
}: WeekdayFieldProps) {
  const { firstDay } = new Intl.Locale(locale).getWeekInfo();
  const days = Array.from({ length: 7 }, (_, i) => (firstDay + i) % 7);
  return (
    <FormGroup label={label}>
      <div {...stylex.props(styles.week)}>
        <ToggleButtonGroup
          multiple
          isDetached
          disallowEmptySelection
          aria-label={label}
          disabled={disabled}
          value={value.map(String)}
          onValueChange={(next) => onValueChange(next.map(Number))}
          {...stylex.props(styles.days)}
        >
          {days.map((day) => (
            <ToggleButton
              key={day}
              value={String(day)}
              aria-label={formatWeekday(locale, day, "long")}
              {...stylex.props(styles.day)}
            >
              {formatWeekday(locale, day, "short")}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </div>
    </FormGroup>
  );
}
