import { Meter as BaseMeter } from "@base-ui/react/meter";
import { Progress as BaseProgress } from "@base-ui/react/progress";
import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { useContentVisible } from "../content-visibility";
import { readingMotion } from "../reading-motion.stylex";
import { fontSize, radius, space, surface, weight } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const sweep = stylex.keyframes({
  from: { transform: "translateX(calc(var(--progress-direction) * -100%))" },
  to: { transform: "translateX(calc(var(--progress-direction) * 350%))" },
});

const styles = stylex.create({
  root: {
    display: "grid",
    gridTemplateAreas: '"label value" "track track"',
    gridTemplateColumns: "minmax(0, 1fr) auto",
    gap: space.s1,
    width: "100%",
    minWidth: 0,
    overflowWrap: "anywhere",
    fontSize: fontSize.uiMd,
    fontWeight: weight.medium,
    lineHeight: "var(--control-line-height-sm)",
  },
  label: { gridArea: "label", width: "fit-content" },
  value: { gridArea: "value", fontVariantNumeric: "tabular-nums" },
  track: {
    gridArea: "track",
    position: "relative",
    overflow: "hidden",
    height: space.s1,
    borderRadius: `calc(${radius.step2xs} / 2)`,
    backgroundColor: surface.default,
  },
  fill: {
    position: "absolute",
    insetInlineStart: 0,
    top: 0,
    height: "100%",
    borderRadius: "inherit",
    backgroundColor: surface.accent,
  },
  indeterminate: {
    "--progress-direction": { default: 1, ":dir(rtl)": -1 },
    width: "40%",
    animationName: sweep,
    animationDuration: "calc(1500ms * var(--motion-scale))",
    animationTimingFunction: "cubic-bezier(0.65, 0, 0.35, 1)",
    animationIterationCount: "infinite",
  },
});

const root = stylex.props(styles.root).className;
const name = stylex.props(styles.label).className;
const figure = stylex.props(styles.value).className;
const track = stylex.props(styles.track).className;
const measured = stylex.props(styles.fill, readingMotion.fraction).className;
const unmeasured = stylex.props(styles.fill, styles.indeterminate).className;
const resting = stylex.props(
  styles.fill,
  styles.indeterminate,
  vocab.paused,
).className;

/** A label heads the bar beside the value; a bar without one names itself for assistive technology. */
type Name =
  | { label: ReactNode; "aria-label"?: undefined }
  | { label?: undefined; "aria-label": string };

type Reading = Name & {
  max?: number;
  locale?: Intl.LocalesArgument;
};

export type ProgressBarProps = Reading & {
  /** `null` while the end is unknown. */
  value: number | null;
  "aria-valuetext"?: string;
};

/** How far work has come. */
export function ProgressBar({ label, ...props }: ProgressBarProps) {
  const isSeen = useContentVisible();
  return (
    <BaseProgress.Root data-slot="progress-bar" {...props} className={root}>
      {label && (
        <>
          <BaseProgress.Label className={name}>{label}</BaseProgress.Label>
          <BaseProgress.Value className={figure} />
        </>
      )}
      <BaseProgress.Track className={track}>
        <BaseProgress.Indicator
          className={({ status }) =>
            status !== "indeterminate"
              ? measured
              : isSeen
                ? unmeasured
                : resting
          }
        />
      </BaseProgress.Track>
    </BaseProgress.Root>
  );
}

export type MeterProps = Reading & { value: number };

/** How much of a known whole is taken. */
export function Meter({ label, ...props }: MeterProps) {
  return (
    <BaseMeter.Root data-slot="meter" {...props} className={root}>
      {label && (
        <>
          <BaseMeter.Label className={name}>{label}</BaseMeter.Label>
          <BaseMeter.Value className={figure} />
        </>
      )}
      <BaseMeter.Track className={track}>
        <BaseMeter.Indicator className={measured} />
      </BaseMeter.Track>
    </BaseMeter.Root>
  );
}
