import { Meter as BaseMeter } from "@base-ui/react/meter";
import { createContext, use, type ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import { FieldContext } from "./field-text";
import {
  progressBarVariants,
  type ProgressBarVariants,
} from "./progress-bar.styles";

const MeterContext = createContext(progressBarVariants());
const METER_FIELD = { Label: BaseMeter.Label };

export interface MeterProps
  extends
    Omit<ComponentPropsWithRef<typeof BaseMeter.Root>, "color">,
    ProgressBarVariants {}

function MeterRoot({ className, color, size, ...props }: MeterProps) {
  const slots = progressBarVariants({ color, size });
  return (
    <MeterContext value={slots}>
      <FieldContext value={METER_FIELD}>
        <BaseMeter.Root
          data-slot="meter"
          {...props}
          className={composeClassName(slots.base(), className)}
        />
      </FieldContext>
    </MeterContext>
  );
}

function MeterOutput({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseMeter.Value>) {
  const slots = use(MeterContext);
  return (
    <BaseMeter.Value
      data-slot="meter-output"
      {...props}
      className={composeClassName(slots.output(), className)}
    />
  );
}

function MeterTrack({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseMeter.Track>) {
  const slots = use(MeterContext);
  return (
    <BaseMeter.Track
      data-slot="meter-track"
      {...props}
      className={composeClassName(slots.track(), className)}
    />
  );
}

function MeterFill({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseMeter.Indicator>) {
  const slots = use(MeterContext);
  return (
    <BaseMeter.Indicator
      data-slot="meter-fill"
      {...props}
      className={composeClassName(slots.fill(), className)}
    />
  );
}

export const Meter = Object.assign(MeterRoot, {
  Root: MeterRoot,
  Output: MeterOutput,
  Track: MeterTrack,
  Fill: MeterFill,
});
