import { useRef, useState } from "react";
import { Button, Input, SettingChoice, SettingField, SettingGroup, Switch } from "@flame/ui";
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

export function SettingFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [enabled, setEnabled] = useState(true);
  const [name, setName] = useState("");
  const input = useRef<HTMLInputElement>(null);
  if (variant === views.invalid.id) {
    return (
      <SettingField
        label={copy.calendarName}
        error={!name.trim() && copy.requiredName}
        action={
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
        }
      >
        <Input
          ref={input}
          value={name}
          onChange={(event) => {
            setName(event.target.value);
            observe("name.length", event.target.value.length);
          }}
        />
      </SettingField>
    );
  }
  return (
    <SettingField label={copy.weekNumbers}>
      <Switch
        checked={enabled}
        disabled={variant === views.disabled.id}
        onCheckedChange={(value) => {
          setEnabled(value);
          observe("weekNumbers", value);
        }}
      />
    </SettingField>
  );
}

export function SettingGroupExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [days, setDays] = useState(variant === views.invalid.id ? [] : [6, 0]);
  return (
    <SettingGroup
      label={copy.quietDays}
      description={copy.muteReminders}
      error={days.length === 0 && copy.chooseQuietDay}
    >
      {[6, 0].map((day) => (
        <Switch
          key={day}
          checked={days.includes(day)}
          disabled={variant === views.disabled.id}
          onCheckedChange={(checked) => {
            setDays(checked ? [...days, day] : days.filter((item) => item !== day));
            observe(weekday(locale, day), checked);
          }}
        >
          {weekday(locale, day)}
        </Switch>
      ))}
    </SettingGroup>
  );
}
