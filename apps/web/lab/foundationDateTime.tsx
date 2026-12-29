import { useState } from "react";
import { DateTimeField, useDateTimeField, WeekdayField } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function DateTimeFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const slot =
    variant === views.calendar.id
      ? ({
          type: "date",
          label: copy.visitDate,
          min: "2026-11-16",
          max: "2026-11-20",
          value: "2026-11-18",
        } as const)
      : variant === views.overnight.id
        ? ({
            type: "time",
            label: copy.nightAccess,
            min: "21:00",
            max: "06:00",
            value: "12:30",
          } as const)
        : ({
            type: "datetime-local",
            label: copy.arrivalTime,
            min: "2026-11-18T08:45",
            max: "2026-11-18T18:00",
            value: variant === views.invalid.id ? "2026-11-18T08:15" : "2026-11-18T09:30",
          } as const);
  const [value, setValue] = useState<string>(slot.value);
  const field = useDateTimeField({
    type: slot.type,
    min: slot.min,
    max: slot.max,
    value,
    disabled: variant === views.disabled.id,
    incomplete: copy.incompleteTime,
    inverted: copy.invertedDates,
    earliest: (min) => copy.earliestTime.replace("{min}", min),
    latest: (max) => copy.latestTime.replace("{max}", max),
    overnight: (min, max) => copy.overnightTime.replace("{min}", min).replace("{max}", max),
    onValueChange(next) {
      setValue(next);
      observe("valueChange", next);
    },
  });
  return <DateTimeField label={slot.label} field={field} />;
}

export function WeekdayFieldExample({ locale, variant, observe }: LabExampleProps) {
  const [days, setDays] = useState([6, 0]);
  return (
    <WeekdayField
      label={foundationMessages[locale].quietDays}
      locale={locale}
      value={days}
      onValueChange={(next) => {
        setDays(next);
        observe("weekdays", next.join(", "));
      }}
      disabled={variant === views.disabled.id}
    />
  );
}
