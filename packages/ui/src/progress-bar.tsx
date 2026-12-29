import { Meter as BaseMeter } from "@base-ui/react/meter";
import { Progress as BaseProgress } from "@base-ui/react/progress";
import type { ReactNode } from "react";
import {
  progressBarClasses,
  type ProgressBarVariants,
} from "./progress-bar.styles";

/** A label heads the bar beside the value; a bar without one names itself for assistive technology. */
type Name =
  | { label: ReactNode; "aria-label"?: undefined }
  | { label?: undefined; "aria-label": string };

type Reading = Name &
  ProgressBarVariants & {
    max?: number;
    locale?: Intl.LocalesArgument;
  };

export type ProgressBarProps = Reading & {
  /** `null` while the end is unknown. */
  value: number | null;
  "aria-valuetext"?: string;
};

/** How far work has come. */
export function ProgressBar({ label, size, ...props }: ProgressBarProps) {
  return (
    <BaseProgress.Root
      data-slot="progress-bar"
      {...props}
      className={progressBarClasses.root}
    >
      {label && (
        <>
          <BaseProgress.Label className={progressBarClasses.label}>
            {label}
          </BaseProgress.Label>
          <BaseProgress.Value className={progressBarClasses.value} />
        </>
      )}
      <BaseProgress.Track className={progressBarClasses.track(size)}>
        <BaseProgress.Indicator
          className={(state) =>
            progressBarClasses.fill(state.status === "indeterminate")
          }
        />
      </BaseProgress.Track>
    </BaseProgress.Root>
  );
}

export type MeterProps = Reading & { value: number };

/** How much of a known whole is taken. */
export function Meter({ label, size, ...props }: MeterProps) {
  return (
    <BaseMeter.Root
      data-slot="meter"
      {...props}
      className={progressBarClasses.root}
    >
      {label && (
        <>
          <BaseMeter.Label className={progressBarClasses.label}>
            {label}
          </BaseMeter.Label>
          <BaseMeter.Value className={progressBarClasses.value} />
        </>
      )}
      <BaseMeter.Track className={progressBarClasses.track(size)}>
        <BaseMeter.Indicator className={progressBarClasses.fill(false)} />
      </BaseMeter.Track>
    </BaseMeter.Root>
  );
}
