import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  Input,
  Select,
  SettingChoice,
  SettingField,
  SettingGroup,
  SettingSwitch,
  SwitchMatrix,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

function weekday(locale: LabLocale, day: number) {
  return new Date(2026, 0, 4 + day).toLocaleDateString(locale, { weekday: "long" });
}

export function SettingChoiceExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const list = variant === views.list.id;
  const trigger = useRef<HTMLButtonElement>(null);
  const [day, setDay] = useState(list ? 6 : 1);
  const [month, setMonth] = useState<number | null>(variant === views.invalid.id ? null : 4);
  if (list || variant === views.segmented.id || variant === views.disabled.id) {
    function choose(value: number) {
      setDay(value);
      observe("weekday", value);
    }
    return (
      <SettingChoice
        ref={trigger}
        segmented={!list}
        label={copy.weekStarts}
        disabled={variant === views.disabled.id}
        options={[0, 1, 6].map((value) => ({ value, label: weekday(locale, value) }))}
        value={day}
        onValueChange={choose}
        action={
          list && (
            <Button
              variant="tertiary"
              disabled={day === 1}
              onClick={() => {
                choose(1);
                trigger.current?.focus();
              }}
            >
              {copy.restoreName}
            </Button>
          )
        }
      />
    );
  }
  return (
    <SettingChoice
      label={copy.firstMonth}
      placeholder="—"
      options={Array.from({ length: 12 }, (_, index) => ({
        value: index + 1,
        label: new Date(2026, index).toLocaleDateString(locale, { month: "long" }),
      }))}
      search={{ label: copy.searchMonth, empty: copy.noMonth }}
      value={month}
      error={month === null && copy.chooseMonth}
      onValueChange={(value) => {
        setMonth(value);
        observe("month", value);
      }}
    />
  );
}

export function SwitchMatrixExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [changes, setChanges] = useState<Record<string, boolean>>({});
  const labels = { saturday: copy.editSat, sunday: copy.editSun };
  return (
    <SwitchMatrix
      label={copy.flowRoute}
      name={copy.stopName}
      rows={[
        {
          id: "pier",
          title: copy.flowDock,
          description: copy.flowDockNote,
          saturday: true,
          sunday: false,
        },
        {
          id: "mill",
          title: copy.flowMill,
          description: copy.flowMillNote,
          saturday: false,
          sunday: true,
        },
        {
          id: "lake",
          title: copy.flowLake,
          description: copy.flowLakeNote,
          saturday: true,
          sunday: true,
        },
      ]}
      identify={(stop) => stop}
      columns={[
        { id: "saturday", label: labels.saturday },
        { id: "sunday", label: labels.sunday },
      ]}
      control={(stop, day) => {
        const key = `${stop.id}.${day}`;
        return {
          label: `${stop.title} · ${labels[day]}`,
          checked: changes[key] ?? stop[day],
          disabled: variant === views.disabled.id && stop.id === "mill",
          onCheckedChange: (checked) => {
            const apply = () => {
              setChanges((current) => ({ ...current, [key]: checked }));
              observe("change", `${key} ${checked}`);
            };
            if (variant === views.pending.id) {
              return new Promise<void>((resolve) => setTimeout(resolve, 2000)).then(apply);
            }
            apply();
          },
        };
      }}
    />
  );
}

export function SettingSwitchExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const control = useRef<HTMLElement>(null);
  const [enabled, setEnabled] = useState(variant !== views.withActions.id);
  const [failed, setFailed] = useState(variant === views.invalid.id);
  function apply(value: boolean) {
    setFailed(false);
    setEnabled(value);
    observe("weekNumbers", value);
  }
  return (
    <SettingSwitch
      ref={control}
      label={copy.weekNumbers}
      description={variant === views.disabled.id ? copy.calendarLocked : undefined}
      error={failed && copy.calendarUpdateFailed}
      checked={enabled}
      disabled={variant === views.disabled.id}
      onCheckedChange={(value) => {
        if (variant === views.pending.id) {
          return new Promise<void>((resolve) => setTimeout(resolve, 2000)).then(() => apply(value));
        }
        apply(value);
      }}
      action={
        variant === views.withActions.id && (
          <Button
            size="sm"
            variant="ghost"
            disabled={enabled}
            onClick={() => {
              apply(true);
              control.current?.focus();
            }}
          >
            {copy.restoreName}
          </Button>
        )
      }
    />
  );
}

export function SettingFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [name, setName] = useState(variant === views.invalid.id ? "" : copy.personal);
  const input = useRef<HTMLInputElement>(null);
  return (
    <SettingField
      label={copy.calendarName}
      error={!name.trim() && copy.requiredName}
      action={
        variant === views.invalid.id && (
          <Button
            variant="tertiary"
            onClick={() => {
              setName(copy.personal);
              observe("restore");
              input.current?.focus();
            }}
          >
            {copy.restoreName}
          </Button>
        )
      }
    >
      <Input
        ref={input}
        disabled={variant === views.disabled.id}
        value={name}
        onChange={(event) => {
          setName(event.target.value);
          observe("name.length", event.target.value.length);
        }}
      />
    </SettingField>
  );
}

const styles = stylex.create({ half: { flex: "1 1 0", minWidth: 0 } });

export function SettingGroupExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [hours, setHours] = useState({ start: 9, end: variant === views.invalid.id ? 8 : 18 });
  const labels = { start: copy.workingHoursStart, end: copy.workingHoursEnd };
  return (
    <SettingGroup
      label={copy.workingHours}
      description={copy.workingHoursNote}
      error={hours.end <= hours.start && copy.endAfterStart}
    >
      {(["start", "end"] as const).map((side) => (
        <Select
          key={side}
          aria-label={labels[side]}
          disabled={variant === views.disabled.id}
          options={Array.from({ length: 24 }, (_, hour) => ({ value: hour, label: `${hour}:00` }))}
          value={hours[side]}
          onValueChange={(hour) => {
            setHours({ ...hours, [side]: hour });
            observe(side, hour);
          }}
          {...stylex.props(styles.half)}
        />
      ))}
    </SettingGroup>
  );
}
