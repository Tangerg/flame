import { Slider as BaseSlider } from "@base-ui/react/slider";
import type { ComponentPropsWithRef, Ref } from "react";
import { composeClassName } from "../class-name";
import { sliderClasses } from "./slider.styles";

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
        (state) => sliderClasses.root(state, showValue),
        className,
      )}
    >
      <BaseSlider.Control className={sliderClasses.control}>
        <BaseSlider.Track className={sliderClasses.track}>
          <BaseSlider.Indicator className={sliderClasses.fill} />
          <BaseSlider.Thumb
            {...props}
            inputRef={ref}
            className={sliderClasses.thumb}
          />
        </BaseSlider.Track>
      </BaseSlider.Control>
      {showValue && <BaseSlider.Value className={sliderClasses.value} />}
    </BaseSlider.Root>
  );
}
