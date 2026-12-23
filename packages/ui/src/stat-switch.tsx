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
import { ItemHighlight } from "./item-highlight";
import {
  color,
  leading,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";

const styles = stylex.create({
  root: {
    isolation: "isolate",
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(6.5rem, 100%), 1fr))",
    gap: space.s1,
    // Figures start on the column's edge; the chosen one's fill reaches into the gutter.
    marginInline: `calc(-1 * ${space.s3})`,
  },
  item: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    justifyContent: "space-between",
    gap: space.s1,
    minWidth: 0,
    paddingBlock: space.s2,
    paddingInline: space.s3,
    borderRadius: radius.row,
    textAlign: "start",
    cursor: {
      default: "var(--cursor-interactive)",
      ':is([aria-disabled="true"])': "default",
    },
    outline: {
      default: "none",
      "@media (forced-colors: active)": "revert-layer",
    },
    boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
  },
  highlight: {
    borderRadius: radius.row,
    backgroundColor: surface.hover,
    // Forced colors drop the fill, and draw this outline instead.
    outlineWidth: 2,
    outlineStyle: "solid",
    outlineColor: "transparent",
    outlineOffset: -2,
  },
  label: {
    color: {
      default: color.muted,
      ':is([aria-checked="true"] > *)': color.foreground,
      ':is(:hover:not([aria-disabled="true"]) > *)': {
        default: null,
        "@media (hover: hover)": color.foreground,
      },
    },
    lineHeight: leading.snug,
    overflowWrap: "anywhere",
  },
  figure: {
    color: {
      default: color.foreground,
      ':is([aria-disabled="true"] > *)': color.muted,
    },
    fontWeight: weight.medium,
    fontVariantNumeric: "tabular-nums",
    overflowWrap: "anywhere",
  },
});

interface Switch {
  value: string;
  layoutId: string;
}

const SwitchContext = createContext<Switch | null>(null);

export interface StatSwitchProps<Value extends string> extends Omit<
  RadioGroup.Props<Value>,
  "className" | "defaultValue" | "style" | "value"
> {
  value: Value;
}

function StatSwitchRoot<Value extends string>({
  value,
  ...props
}: StatSwitchProps<Value>) {
  const layoutId = useId();
  const chosen = useMemo(() => ({ value, layoutId }), [value, layoutId]);
  return (
    <SwitchContext value={chosen}>
      <RadioGroup
        data-slot="stat-switch"
        {...props}
        value={value}
        {...stylex.props(styles.root)}
      />
    </SwitchContext>
  );
}

export interface StatSwitchItemProps {
  value: string;
  label: ReactNode;
  /** Such as a measure nothing reported, whose figure is still shown. */
  disabled?: boolean;
  /** The figure itself. */
  children: ReactNode;
  ref?: Ref<HTMLElement>;
}

function StatSwitchItem({
  value,
  label,
  disabled,
  children,
  ref,
}: StatSwitchItemProps) {
  const chosen = use(SwitchContext);
  if (!chosen) throw new Error("a stat must render inside StatSwitch");
  return (
    <Radio.Root
      ref={ref}
      data-slot="stat-switch-item"
      value={value}
      disabled={disabled}
      nativeButton
      render={<ButtonPrimitive />}
      {...stylex.props(styles.item)}
    >
      {chosen.value === value && (
        <ItemHighlight layoutId={chosen.layoutId} styles={styles.highlight} />
      )}
      <span {...stylex.props(styles.label, type.uiSm)}>{label}</span>
      <bdi {...stylex.props(type.displaySm, styles.figure)}>{children}</bdi>
    </Radio.Root>
  );
}

/** Headline figures of which one at a time is examined, such as in the plot below them. */
export const StatSwitch = Object.assign(StatSwitchRoot, {
  Root: StatSwitchRoot,
  Item: StatSwitchItem,
});
