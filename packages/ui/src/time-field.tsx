import { useState } from "react";
import { formatClock } from "./date-time";
import { SuggestField, type SuggestFieldProps } from "./suggest-field";

export interface TimeFieldProps extends Omit<SuggestFieldProps, "suggestions"> {
  /** Hours and minutes of the day, as in "09:30". */
  value: string;
  onValueChange(value: string): void;
  locale: string;
}

const timeOf = (hour: number, minute: number) =>
  [hour, minute].map((part) => String(part).padStart(2, "0")).join(":");

const HALF_HOURS = Array.from({ length: 48 }, (_, half) =>
  timeOf(Math.floor(half / 2), (half % 2) * 30),
);

// Every hour of this day exists wherever the reader is.
const at = (hour: number, minute = 0) => new Date(2020, 0, 1, hour, minute);

function writeTime(time: string, locale: string) {
  const [hour, minute] = time.split(":").map(Number);
  return formatClock(locale, at(hour!, minute));
}

const wordIn = (text: string) => text.toLowerCase().replace(/[\d\s:.h]/g, "");

function dayHalves(locale: string) {
  const format = new Intl.DateTimeFormat(locale, {
    hour: "numeric",
    hour12: true,
  });
  const [morning, afternoon] = [1, 13].map((hour) =>
    format
      .formatToParts(at(hour))
      .filter(({ type }) => type === "dayPeriod")
      .map(({ value }) => wordIn(value)),
  );
  return {
    morning: ["a", "am", ...morning!],
    afternoon: ["p", "pm", ...afternoon!],
  };
}

/** Reads "1430", "14:30", "14h30" and "2:30 pm", also in the locale's own words. */
function readTime(written: string, locale: string) {
  const text = written.normalize("NFKC");
  const word = wordIn(text);
  const { morning, afternoon } = dayHalves(locale);
  if (word && ![...morning, ...afternoon].includes(word)) return undefined;
  const numbers = text.match(/\d+/g) ?? [];
  const [hours, minutes = "0", ...rest] =
    numbers.length === 1 && numbers[0]!.length > 2
      ? [numbers[0]!.slice(0, -2), numbers[0]!.slice(-2)]
      : numbers;
  let hour = Number(hours ?? NaN);
  if (word) {
    if (hour < 1 || hour > 12) return undefined;
    hour = (hour % 12) + (afternoon.includes(word) ? 12 : 0);
  }
  const minute = Number(minutes);
  return hour < 24 && minute < 60 && rest.length === 0
    ? timeOf(hour, minute)
    : undefined;
}

/** A time of day, written as the reader's clock shows it or picked by the half hour. */
export function TimeField({
  locale,
  onBlur,
  onKeyDown,
  onMouseDown,
  onValueChange,
  value,
  ...props
}: TimeFieldProps) {
  const [draft, setDraft] = useState<{ text: string; before: string }>();
  const unreadable =
    draft !== undefined && readTime(draft.text, locale) === undefined;
  return (
    <SuggestField
      {...props}
      aria-invalid={unreadable || props["aria-invalid"]}
      value={draft?.text ?? writeTime(value, locale)}
      suggestions={[...new Set([...HALF_HOURS, value])]
        .sort()
        .map((time) => ({ value: writeTime(time, locale) }))}
      onValueChange={(text) => {
        const before = draft?.before ?? value;
        setDraft({ text, before });
        onValueChange(readTime(text, locale) ?? before);
      }}
      onBlur={(event) => {
        setDraft(undefined);
        onBlur?.(event);
      }}
      onMouseDown={(event) => {
        onMouseDown?.(event);
        // As with Tab, the whole time is selected for the next one to replace.
        const input = event.currentTarget;
        if (input === input.ownerDocument.activeElement) return;
        event.preventDefault();
        input.focus();
        input.select();
      }}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        // Its form would save another time than the one written here.
        if (event.key === "Enter" && unreadable) event.preventDefault();
      }}
    />
  );
}
