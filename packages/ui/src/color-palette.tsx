import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { ColorField } from "./color-field";
import { FieldOption } from "./form";
import { allowRadioSubmit } from "./form-attempt";
import { useSharedRef } from "./shared-ref";
import { color, corner, layout, space, surface } from "./tokens.stylex";

const styles = stylex.create({
  palette: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
    maxWidth: "100%",
  },
  presets: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1,
    minWidth: 0,
    // The first color, not the room around it, stands on the column's edge.
    marginInlineStart: `calc((${space.s5} - var(--swatch-target)) / 2)`,
    "--swatch-target": "max(2rem,var(--control-target-min,0px))",
  },
  target: {
    display: "grid",
    placeItems: "center",
    width: "var(--swatch-target)",
    height: "var(--swatch-target)",
    padding: 0,
    backgroundColor: { default: "transparent", ":hover": surface.hover },
    cursor: "var(--cursor-interactive)",
  },
  swatch: {
    width: space.s5,
    height: space.s5,
    forcedColorAdjust: "none",
    boxShadow:
      "inset 0 0 0 1px color-mix(in srgb, var(--foreground) 18%, transparent)",
  },
  selected: {
    outline: `2px solid ${color.foreground}`,
    outlineOffset: 2,
  },
  custom: { width: "8rem", maxWidth: "100%" },
});

export interface ColorPreset {
  label: string;
  value: string;
  preview?: string;
}

export interface ColorPaletteProps {
  label: string;
  hexLabel: string;
  pickLabel: string;
  options: readonly ColorPreset[];
  value: string;
  onValueChange(value: string): void;
  selectedRef?: Ref<HTMLElement>;
}

export function ColorPalette({
  label,
  hexLabel,
  pickLabel,
  options,
  value,
  onValueChange,
  selectedRef,
}: ColorPaletteProps) {
  const target = useSharedRef<HTMLElement>(null, selectedRef);
  const presets = new Map<string, ColorPreset>();
  for (const option of options) {
    const key = option.value.toLowerCase();
    if (!presets.has(key)) presets.set(key, option);
  }
  const selected = presets.get(value.toLowerCase());
  return (
    <div data-slot="color-palette" {...stylex.props(styles.palette)}>
      {presets.size > 0 && (
        <RadioGroup<string | null>
          aria-label={label}
          value={selected?.value ?? null}
          onValueChange={(next) => {
            if (next !== null) onValueChange(next);
          }}
          {...stylex.props(styles.presets)}
        >
          {Array.from(presets.values(), (option) => (
            <FieldOption key={option.value}>
              <Radio.Root
                value={option.value}
                aria-label={option.label}
                title={option.label}
                onKeyDown={allowRadioSubmit}
                nativeButton
                render={
                  <ButtonPrimitive
                    ref={option === selected ? target : undefined}
                    aria-labelledby={undefined}
                  />
                }
                {...stylex.props(styles.target, corner.pill)}
              >
                <span
                  aria-hidden
                  style={{ backgroundColor: option.preview ?? option.value }}
                  {...stylex.props(
                    styles.swatch,
                    corner.pill,
                    selected === option && styles.selected,
                  )}
                />
              </Radio.Root>
            </FieldOption>
          ))}
        </RadioGroup>
      )}
      <ColorField
        ref={selected ? undefined : target}
        value={value}
        aria-label={hexLabel}
        pickLabel={pickLabel}
        onValueChange={onValueChange}
        {...stylex.props(styles.custom)}
      />
    </div>
  );
}
