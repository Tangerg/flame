import { Progress as BaseProgress } from "@base-ui/react/progress";
import { createContext, use, type ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import { FieldContext } from "./field-text";
import {
  progressBarVariants,
  type ProgressBarVariants,
} from "./progress-bar.styles";

const ProgressContext = createContext(progressBarVariants());

const PROGRESS_FIELD = { Label: BaseProgress.Label };

export interface ProgressBarProps
  extends
    Omit<ComponentPropsWithRef<typeof BaseProgress.Root>, "color">,
    ProgressBarVariants {}

function ProgressBarRoot({
  className,
  color,
  size,
  ...props
}: ProgressBarProps) {
  const slots = progressBarVariants({ color, size });
  return (
    <ProgressContext value={slots}>
      <FieldContext value={PROGRESS_FIELD}>
        <BaseProgress.Root
          data-slot="progress-bar"
          {...props}
          className={composeClassName(slots.base(), className)}
        />
      </FieldContext>
    </ProgressContext>
  );
}

function ProgressBarOutput({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseProgress.Value>) {
  const slots = use(ProgressContext);
  return (
    <BaseProgress.Value
      data-slot="progress-bar-output"
      {...props}
      className={composeClassName(slots.output(), className)}
    />
  );
}

function ProgressBarTrack({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseProgress.Track>) {
  const slots = use(ProgressContext);
  return (
    <BaseProgress.Track
      data-slot="progress-bar-track"
      {...props}
      className={composeClassName(slots.track(), className)}
    />
  );
}

function ProgressBarFill({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseProgress.Indicator>) {
  const slots = use(ProgressContext);
  return (
    <BaseProgress.Indicator
      data-slot="progress-bar-fill"
      {...props}
      className={composeClassName(
        (state) => slots.fill(state.status === "indeterminate"),
        className,
      )}
    />
  );
}

export const ProgressBar = Object.assign(ProgressBarRoot, {
  Root: ProgressBarRoot,
  Output: ProgressBarOutput,
  Track: ProgressBarTrack,
  Fill: ProgressBarFill,
});
