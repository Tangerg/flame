import { Slider as BaseSlider } from "@base-ui/react/slider";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import { FieldContext } from "./field-text";
import { sliderClasses } from "./slider.styles";

const SLIDER_FIELD = { Label: BaseSlider.Label };

export type SliderProps<Value extends number | readonly number[]> =
  BaseSlider.Root.Props<Value>;

function SliderRoot<Value extends number | readonly number[]>({
  className,
  ...props
}: SliderProps<Value>) {
  return (
    <FieldContext value={SLIDER_FIELD}>
      <BaseSlider.Root
        data-slot="slider"
        {...props}
        className={composeClassName(sliderClasses.root, className)}
      />
    </FieldContext>
  );
}

function SliderOutput({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseSlider.Value>) {
  return (
    <BaseSlider.Value
      data-slot="slider-output"
      {...props}
      className={composeClassName(sliderClasses.output, className)}
    />
  );
}

// HeroUI's track is both the hit area and the bar; Base UI splits them, so the bar fills the
// control's content box, inside the transparent borders that give the thumb room at each end.
function SliderTrack({
  children,
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseSlider.Control>) {
  return (
    <BaseSlider.Control
      data-slot="slider-track"
      data-fill-start=""
      {...props}
      className={composeClassName(sliderClasses.track, className)}
    >
      <BaseSlider.Track
        style={{ position: "relative", height: "100%", width: "100%" }}
      >
        {children}
      </BaseSlider.Track>
    </BaseSlider.Control>
  );
}

function SliderFill({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseSlider.Indicator>) {
  return (
    <BaseSlider.Indicator
      data-slot="slider-fill"
      {...props}
      className={composeClassName(sliderClasses.fill, className)}
    />
  );
}

function SliderThumb({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseSlider.Thumb>) {
  return (
    <BaseSlider.Thumb
      data-slot="slider-thumb"
      {...props}
      className={composeClassName(sliderClasses.thumb, className)}
    />
  );
}

export const Slider = Object.assign(SliderRoot, {
  Root: SliderRoot,
  Output: SliderOutput,
  Track: SliderTrack,
  Fill: SliderFill,
  Thumb: SliderThumb,
});
