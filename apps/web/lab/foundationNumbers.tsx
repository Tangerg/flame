import { useState } from "react";
import { Button, QuantityField, RangeField, useLiveCount, useRangeField } from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

function PrintCount({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [copies, setCopies] = useState<number | null>(3);
  const field = useLiveCount({
    min: 1,
    max: 12,
    locale,
    value: copies,
    onValueChange(next) {
      setCopies(next);
      observe("valueChange", next);
    },
  });
  return (
    <div {...stylex.props(styles.stack)}>
      <QuantityField.Bound
        field={field}
        label={copy.printCopies}
        decreaseLabel={copy.decrease}
        increaseLabel={copy.increase}
        invalidMessage={copy.printBounds}
      />
      <div {...stylex.props(styles.row)}>
        <output aria-label={copy.printPages} {...stylex.props(styles.value)}>
          {copies === null ? "—" : `${copy.perCopy} × ${copies} = ${4 * copies}`}
        </output>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => {
            field.discard();
            setCopies(3);
            observe("valueChange", 3);
          }}
        >
          {copy.reset}
        </Button>
      </div>
    </div>
  );
}

export function QuantityFieldExample(props: LabExampleProps) {
  return props.variant === views.liveCount.id ? (
    <PrintCount {...props} />
  ) : (
    <FormQuantity {...props} />
  );
}

function FormQuantity({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const decimal = variant === views.decimal.id;
  const [value, setValue] = useState<number | null>(
    variant === views.invalid.id ? null : decimal ? 1.25 : 3,
  );
  return (
    <QuantityField
      label={decimal ? copy.delaySeconds : copy.printCopies}
      decreaseLabel={copy.decrease}
      increaseLabel={copy.increase}
      locale={locale}
      decimalPlaces={decimal ? 3 : 0}
      min={decimal ? 0 : 1}
      max={decimal ? 10 : 12}
      value={value}
      error={!decimal && value === null && copy.enterCopies}
      invalidMessage={decimal ? copy.delayBounds : copy.printBounds}
      disabled={variant === views.disabled.id}
      onValueChange={(next) => {
        setValue(next);
        observe("valueChange", next);
      }}
    />
  );
}

const exposure = {
  min: -2,
  max: 2,
  step: 0.5,
  at: (index: number) => index / 2 - 2,
  index: (value: number) => Math.round((value + 2) * 2),
};

export function RangeFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(variant === views.invalid.id ? undefined : 0.5);
  const field = useRangeField({
    scale: exposure,
    locale,
    continuous: variant === views.continuous.id,
    disabled: variant === views.disabled.id,
    value,
    onValueChange: (next) => {
      setValue(next);
      observe("valueChange", next);
    },
    invalidRange: (min, max) => copy.exposureBounds.replace("{min}", min).replace("{max}", max),
    invalidStep: (lower, upper) =>
      copy.closestStops.replace("{lower}", lower).replace("{upper}", upper),
  });
  return <RangeField field={field} label={copy.exposureLabel} exactLabel={copy.exposureExact} />;
}
