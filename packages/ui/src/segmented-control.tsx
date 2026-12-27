import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useId,
  useMemo,
  type ReactNode,
  type Ref,
} from "react";
import { ButtonPrimitive } from "./button-primitive";
import { FieldOption } from "./form";
import { allowRadioSubmit } from "./form-attempt";
import { ItemHighlight } from "./item-highlight";
import {
  color,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";

const thumbRadius = `max(0px, calc(${radius.button} - ${space.s0_5}))`;

const styles = stylex.create({
  track: {
    position: "relative",
    // The thumb slides between the track and every label, so the segments share this
    // stacking context instead of opening their own.
    isolation: "isolate",
    display: "inline-flex",
    flexWrap: "wrap",
    width: "fit-content",
    maxWidth: "100%",
    minWidth: 0,
    boxSizing: "border-box",
    gap: space.s0_5,
    padding: space.s0_5,
    borderRadius: radius.button,
    backgroundColor: surface.default,
  },
  sm: {
    "--segment-height":
      "max(var(--control-height-sm, 1.75rem), var(--control-target-min, 0px))",
  },
  md: {
    "--segment-height":
      "max(var(--control-height-md, 2rem), var(--control-target-min, 0px))",
  },
  fullWidth: { display: "flex", width: "100%" },
  unavailable: { opacity: "var(--disabled-opacity)" },
  segment: {
    position: "relative",
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    gap: space.s1_5,
    minWidth: 0,
    maxWidth: "100%",
    minHeight: `calc(var(--segment-height) - 2 * ${space.s0_5})`,
    // With the track's own inset the first label starts where a field's text does.
    paddingInline: `calc(${space.s3} - ${space.s0_5})`,
    borderRadius: thumbRadius,
    color: {
      default: color.muted,
      ':is([aria-checked="true"])': color.foreground,
      ":hover:not([aria-disabled=true], :disabled)": {
        default: null,
        "@media (hover: hover)": color.foreground,
      },
    },
    fontWeight: weight.medium,
    lineHeight: leading.snug,
    textAlign: "center",
    overflowWrap: "anywhere",
    userSelect: "none",
    cursor: {
      default: "var(--cursor-interactive)",
      ":is([aria-disabled=true], :disabled)": "var(--cursor-disabled)",
    },
    outline: {
      default: "none",
      "@media (forced-colors: active)": "revert-layer",
    },
    boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  stretch: { flex: "1 1 0" },
  // The track already dims; fading each segment too would lift its thumb over the labels.
  inTrack: { opacity: 1 },
  thumb: {
    borderRadius: thumbRadius,
    backgroundColor: surface.segment,
    boxShadow: "var(--surface-shadow)",
    // Forced colors drop the fill and shadow, and draw this outline instead.
    outlineWidth: 2,
    outlineStyle: "solid",
    outlineColor: "transparent",
    outlineOffset: -2,
  },
});

interface Track {
  value: unknown;
  layoutId: string;
  size: "sm" | "md";
  fullWidth: boolean;
  disabled: boolean;
}

const TrackContext = createContext<Track | null>(null);

type SegmentValue = string | number | boolean;

export interface SegmentedControlProps<
  Value extends SegmentValue | null,
> extends Omit<
  RadioGroup.Props<Value>,
  "className" | "defaultValue" | "style" | "value"
> {
  /** `null` while nothing is chosen yet. */
  value: Value;
  size?: "sm" | "md";
  fullWidth?: boolean;
}

function SegmentedControlRoot<Value extends SegmentValue | null>({
  value,
  size = "md",
  fullWidth = false,
  disabled = false,
  ...props
}: SegmentedControlProps<Value>) {
  const layoutId = useId();
  const track = useMemo(
    () => ({ value, layoutId, size, fullWidth, disabled }),
    [value, layoutId, size, fullWidth, disabled],
  );
  return (
    <TrackContext value={track}>
      <RadioGroup
        data-slot="segmented-control"
        {...props}
        value={value}
        disabled={disabled}
        {...stylex.props(
          styles.track,
          styles[size],
          fullWidth && styles.fullWidth,
          disabled && styles.unavailable,
        )}
      />
    </TrackContext>
  );
}

export interface SegmentedControlItemProps<
  Value extends SegmentValue,
> extends Omit<
  Radio.Root.Props<Value>,
  "className" | "nativeButton" | "ref" | "render" | "style"
> {
  ref?: Ref<HTMLButtonElement>;
  children: ReactNode;
}

function SegmentedControlItem<Value extends SegmentValue>({
  value,
  ref,
  children,
  onKeyDown,
  ...props
}: SegmentedControlItemProps<Value>) {
  const track = use(TrackContext);
  if (!track) throw new Error("a segment must render inside SegmentedControl");
  return (
    <FieldOption>
      <Radio.Root
        data-slot="segmented-control-item"
        {...props}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          allowRadioSubmit(event);
        }}
        value={value}
        nativeButton
        render={
          <ButtonPrimitive
            ref={ref}
            aria-labelledby={props["aria-labelledby"]}
          />
        }
        {...stylex.props(
          styles.segment,
          track.size === "sm" ? type.uiSm : type.uiMd,
          track.fullWidth && styles.stretch,
          track.disabled && styles.inTrack,
        )}
      >
        {Object.is(track.value, value) && (
          <ItemHighlight layoutId={track.layoutId} styles={styles.thumb} />
        )}
        {children}
      </Radio.Root>
    </FieldOption>
  );
}

/** One choice out of a few short ones, all visible, applied as soon as it is picked. */
export const SegmentedControl = Object.assign(SegmentedControlRoot, {
  Root: SegmentedControlRoot,
  Item: SegmentedControlItem,
});
