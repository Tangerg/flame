import * as stylex from "@stylexjs/stylex";
import type { SelectSearch } from "../basic/select";
import { SettingChoice, type SettingChoiceProps } from "./setting-choice";
import { corner, radius, space } from "../tokens.stylex";

const styles = stylex.create({
  swatch: {
    position: "relative",
    display: "flex",
    height: space.s4,
    width: space.s6,
    flexShrink: 0,
    overflow: "hidden",
    borderRadius: radius.step2xs,
    outline: "1px solid var(--color-media-edge)",
    outlineOffset: "-1px",
  },
  pane: {
    position: "absolute",
    insetInline: "3px",
    top: "3px",
    bottom: "2px",
    borderRadius: "max(0px, calc(var(--shape-2xs) - 3px))",
  },
  dot: {
    position: "absolute",
    bottom: "2px",
    insetInlineEnd: "2px",
    height: space.s1,
    width: space.s1,
  },
  half: { flex: 1 },
});

export interface ThemeOption<Value extends string> {
  value: Value;
  label: string;
  colors:
    | { background?: string; surface?: string; accent: string }
    | { light: string | undefined; dark: string | undefined };
}

export type ThemeChoiceProps<Value extends string> = Pick<
  SettingChoiceProps<Value>,
  "label" | "ref" | "disabled" | "onValueChange"
> & {
  options: readonly ThemeOption<Value>[];
  value: Value;
  search: SelectSearch;
};

function Preview({ colors }: Pick<ThemeOption<string>, "colors">) {
  return (
    <span
      aria-hidden="true"
      data-slot="theme-preview"
      style={{
        backgroundColor: "accent" in colors ? colors.background : undefined,
      }}
      {...stylex.props(styles.swatch)}
    >
      {"accent" in colors ? (
        <>
          <span
            {...stylex.props(styles.pane)}
            style={{ backgroundColor: colors.surface }}
          />
          <span
            {...stylex.props(styles.dot, corner.pill)}
            style={{ backgroundColor: colors.accent }}
          />
        </>
      ) : (
        <>
          <span
            {...stylex.props(styles.half)}
            style={{ backgroundColor: colors.dark }}
          />
          <span
            {...stylex.props(styles.half)}
            style={{ backgroundColor: colors.light }}
          />
        </>
      )}
    </span>
  );
}

export function ThemeChoice<Value extends string>({
  options,
  ...props
}: ThemeChoiceProps<Value>) {
  return (
    <SettingChoice
      {...props}
      options={options.map(({ value, label, colors }) => ({
        value,
        label,
        preview: <Preview colors={colors} />,
      }))}
    />
  );
}
