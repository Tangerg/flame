import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  FormField,
  FormGroup,
  Input,
  QuantityField,
  Select,
  TimeField,
  ToggleButton,
  ToggleButtonGroup,
  vocab,
} from "@flame/ui";
import {
  cronOf,
  KINDS,
  repeatOf,
  repeatText,
  weekdayName,
  weekOf,
  type Kind,
  type Repeat,
} from "./repeat";

// Installed component bundles use host UI styles without StyleX compilation.
const WIDE = { gridColumn: "1 / -1" };

const INTERVALS = {
  minutes: [5, 10, 15, 20, 30],
  hours: [1, 2, 3, 4, 6, 8, 12],
};
// What a kind begins with where the one before had nothing for it.
const FIRST: Partial<Record<Kind, Partial<Repeat>>> = {
  minutes: { every: 15 },
  hours: { every: 1, minute: 0 },
};
// Some months end before it.
const SHORTEST_MONTH = 28;

const twoDigits = (value: number) => String(value).padStart(2, "0");

/** Writes a cron expression by its kind; the kinds it has no controls for are written out. */
export function RepeatFields({
  cron,
  missingDay,
  onMissingDayChange,
  error,
  disabled,
  onChange,
  locale,
  t,
}: {
  cron: string;
  missingDay: boolean;
  onMissingDayChange(missing: boolean): void;
  error: string | undefined;
  disabled: boolean;
  onChange(cron: string): void;
  locale: string;
  t: Translate;
}) {
  const repeat = repeatOf(cron);
  // An expression being written out may pass through one of the other kinds.
  const [written, setWritten] = useState(repeat.kind === "custom");
  const kind = written ? "custom" : repeat.kind;
  const put = (change: Partial<Repeat>) =>
    onChange(cronOf({ ...repeat, ...change }));
  return (
    <>
      <FormField label={t("field.repeat")}>
        <Select
          value={kind}
          disabled={disabled}
          onValueChange={(next) => {
            if (next !== "monthly") onMissingDayChange(false);
            setWritten(next === "custom");
            if (next !== "custom" && next !== repeat.kind) {
              put({ ...FIRST[next], kind: next });
            }
          }}
          options={KINDS.map((value) => ({
            value,
            label: t(`repeat.kind.${value}`),
          }))}
        />
      </FormField>
      {(kind === "minutes" || kind === "hours") && (
        <FormField label={t("field.interval")}>
          <Select
            value={repeat.every}
            disabled={disabled}
            onValueChange={(every) => put({ every })}
            options={[...new Set([...INTERVALS[kind], repeat.every])]
              .sort((a, b) => a - b)
              .map((every) => ({
                value: every,
                label: repeatText(cronOf({ ...repeat, every }), locale, t),
              }))}
          />
        </FormField>
      )}
      {kind === "monthly" && (
        <QuantityField
          label={t("field.day")}
          hint={repeat.day > SHORTEST_MONTH && t("field.day.hint")}
          invalidMessage={t("common.integerRange", { min: 1, max: 31 })}
          value={missingDay ? null : repeat.day}
          min={1}
          max={31}
          disabled={disabled}
          onValueChange={(day) => {
            onMissingDayChange(day === null);
            if (day === null) {
              onChange(cron);
            } else {
              put({ day });
            }
          }}
          decreaseLabel={t("field.day.earlier")}
          increaseLabel={t("field.day.later")}
        />
      )}
      {(kind === "daily" || kind === "weekly" || kind === "monthly") && (
        <FormField label={t("field.time")}>
          <TimeField
            value={`${twoDigits(repeat.hour)}:${twoDigits(repeat.minute)}`}
            disabled={disabled}
            locale={locale}
            onValueChange={(time) => {
              const [hour, minute] = time.split(":").map(Number);
              put({ hour, minute });
            }}
          />
        </FormField>
      )}
      {kind === "weekly" && (
        <div style={WIDE}>
          <FormGroup label={t("field.weekdays")}>
            <ToggleButtonGroup
              multiple
              isDetached
              disallowEmptySelection
              disabled={disabled}
              value={repeat.weekdays.map(String)}
              onValueChange={(days) => put({ weekdays: days.map(Number) })}
            >
              {weekOf(locale).map((day) => (
                <ToggleButton
                  key={day}
                  value={String(day)}
                  aria-label={weekdayName(locale, day, "long")}
                >
                  {weekdayName(locale, day, "short")}
                </ToggleButton>
              ))}
            </ToggleButtonGroup>
          </FormGroup>
        </div>
      )}
      {kind === "custom" && (
        <FormField
          label={t("field.cron")}
          hint={t("field.cron.hint")}
          error={error}
        >
          <Input
            value={cron}
            placeholder="0 9 * * 1"
            disabled={disabled}
            onChange={({ target }) => onChange(target.value)}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            {...stylex.props(vocab.mono)}
          />
        </FormField>
      )}
    </>
  );
}
