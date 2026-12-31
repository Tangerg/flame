import { Slider as BaseSlider } from "@base-ui/react/slider";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef, Ref } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import {
  color,
  fontSize,
  layout,
  motion,
  radius,
  surface,
} from "../tokens.stylex";

const height = "1.25rem";
// Half the thumb hangs over the track at each end.
const thumbWidth = "1.75rem";
const overhang = "0.75rem";

const styles = stylex.create({
  root: { "@layer components": { width: "100%" } },
  withValue: {
    "@layer components": {
      display: "grid",
      gridTemplateColumns: "minmax(0,1fr) minmax(3ch,auto)",
      alignItems: "center",
      gap: layout.contentGap,
    },
  },
  value: {
    color: color.muted,
    fontSize: fontSize.uiMd,
    fontVariantNumeric: "tabular-nums",
    textAlign: "end",
  },
  // The borders give the thumb room at each end of the bar: filled where the
  // range starts, open where it stops.
  control: {
    position: "relative",
    width: "100%",
    height,
    borderRadius: radius.sm,
    backgroundColor: surface.default,
    borderInlineWidth: overhang,
    borderInlineStyle: "solid",
    borderInlineStartColor: {
      default: surface.accent,
      "@media (forced-colors: active)": "Highlight",
    },
    borderInlineEndColor: {
      default: "transparent",
      "@media (forced-colors: active)": "Canvas",
    },
    outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
  },
  track: { position: "relative", width: "100%", height: "100%" },
  fill: {
    position: "absolute",
    height: "100%",
    pointerEvents: "none",
    backgroundColor: {
      default: surface.accent,
      "@media (forced-colors: active)": "Highlight",
    },
  },
  thumb: {
    position: "absolute",
    top: "50%",
    width: thumbWidth,
    height: "100%",
    display: "grid",
    placeItems: "center",
    cursor: "grab",
    borderRadius: radius.sm,
    backgroundColor: surface.accent,
    outline: { ":has(:focus-visible)": "var(--focus-ring)" },
    outlineOffset: "var(--focus-ring-offset)",
    "::after": {
      content: '""',
      width: "1.5rem",
      height: "1rem",
      borderRadius: radius.xs,
      backgroundColor: "white",
      boxShadow: "var(--field-shadow)",
      outline: { "@media (forced-colors: active)": "2px solid ButtonText" },
      outlineOffset: { "@media (forced-colors: active)": -2 },
      scale: "var(--slider-thumb-scale, 1)",
      transitionProperty: "scale",
      transitionDuration: motion.fast,
      transitionTimingFunction: motion.easeState,
    },
  },
  dragging: { cursor: "grabbing", "--slider-thumb-scale": motion.pressThumb },
  resting: { cursor: "default" },
});

export interface SliderProps
  extends
    Pick<
      BaseSlider.Root.Props<number>,
      "className" | "disabled" | "max" | "min" | "step" | "style"
    >,
    Pick<
      ComponentPropsWithRef<typeof BaseSlider.Thumb>,
      "aria-describedby" | "aria-label" | "aria-labelledby"
    > {
  value: number;
  onValueChange(value: number): void;
  /** Writes the figure after the bar, where it says something to the reader. */
  showValue?: boolean;
  ref?: Ref<HTMLInputElement>;
}

/** A value picked by feel within its range. */
export function Slider({
  className,
  disabled,
  max,
  min,
  onValueChange,
  ref,
  showValue = false,
  step,
  style,
  value,
  ...props
}: SliderProps) {
  return (
    <BaseSlider.Root
      data-slot="slider"
      disabled={disabled}
      max={max}
      min={min}
      onValueChange={(next) => onValueChange(next)}
      step={step}
      style={style}
      value={value}
      className={composeClassName(
        (state) =>
          stylex.props(
            styles.root,
            showValue && styles.withValue,
            state.disabled && controlStyles.disabled,
          ).className,
        className,
      )}
    >
      <BaseSlider.Control {...stylex.props(styles.control)}>
        <BaseSlider.Track {...stylex.props(styles.track)}>
          <BaseSlider.Indicator {...stylex.props(styles.fill)} />
          <BaseSlider.Thumb
            {...props}
            inputRef={ref}
            className={(state) =>
              stylex.props(
                styles.thumb,
                state.dragging && styles.dragging,
                state.disabled && styles.resting,
              ).className
            }
          />
        </BaseSlider.Track>
      </BaseSlider.Control>
      {showValue && <BaseSlider.Value {...stylex.props(styles.value)} />}
    </BaseSlider.Root>
  );
}
