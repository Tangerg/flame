import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import * as stylex from "@stylexjs/stylex";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
} from "react";
import { ButtonPrimitive } from "./button-primitive";
import { useFontSize } from "./font-scale";
import { FieldOption } from "./form";
import { allowRadioSubmit } from "./form-attempt";
import { readingMotion } from "./reading-motion.stylex";
import {
  color,
  corner,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";

const styles = stylex.create({
  root: { minWidth: 0, overflowWrap: "anywhere" },
  track: { display: "flex", alignItems: "stretch" },
  stacked: { flexDirection: "column" },
  item: {
    position: "relative",
    display: "flex",
    flex: "1 1 0",
    minWidth: 0,
    flexDirection: "column",
    alignItems: "center",
    gap: space.s1,
    paddingBlock: space.s1_5,
    paddingInline: space.s1,
    cursor: "var(--cursor-interactive)",
    borderRadius: radius.row,
    outline: {
      default: "none",
      "@media (forced-colors: active)": "revert-layer",
    },
    boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
    textAlign: "center",
    color: color.foregroundSoft,
    backgroundColor: {
      default: null,
      ":hover:not([aria-disabled=true], :disabled)": {
        default: null,
        "@media (hover: hover)": surface.hover,
      },
    },
  },
  row: {
    flex: "none",
    flexDirection: "row",
    alignItems: "flex-start",
    gap: space.s3,
    textAlign: "start",
  },
  rowLabel: {
    display: "flex",
    alignItems: "center",
    minHeight: "2rem",
    minWidth: 0,
  },
  index: {
    display: "grid",
    flex: "none",
    placeItems: "center",
    width: "2rem",
    height: "2rem",
    fontVariantNumeric: "tabular-nums",
    color: color.muted,
    boxShadow: `inset 0 0 0 1px ${surface.borderStrong}`,
  },
  selected: { color: color.accentSoftForeground, fontWeight: weight.medium },
  current: {
    color: color.accentForeground,
    backgroundColor: surface.accent,
    boxShadow: "none",
    outline: {
      default: null,
      "@media (forced-colors: active)": "2px solid Highlight",
    },
  },
  line: {
    position: "absolute",
    pointerEvents: "none",
    insetInlineStart: "calc(50% + 1.4rem)",
    insetBlockStart: `calc(${space.s1_5} + 1rem)`,
    width: "calc(100% - 2.8rem)",
    height: 1,
    backgroundColor: surface.borderStrong,
    color: color.muted,
  },
  down: {
    insetInlineStart: `calc(${space.s1} + 1rem)`,
    insetBlockStart: `calc(${space.s1_5} + 2rem + 2px)`,
    width: 1,
    height: "calc(100% - 2rem - 4px)",
  },
  arrow: {
    position: "absolute",
    insetInlineEnd: 0,
    top: "50%",
    width: 6,
    height: 6,
    borderBlockStartWidth: 1,
    borderInlineEndWidth: 1,
    borderStyle: "solid",
    borderColor: "currentColor",
    transform: {
      default: "translateY(-50%) rotate(45deg)",
      ":dir(rtl)": "translateY(-50%) rotate(-45deg)",
    },
  },
  arrowDown: {
    top: "auto",
    bottom: 0,
    left: "50%",
    transform: {
      default: "translateX(-50%) rotate(135deg)",
      ":dir(rtl)": "translateX(-50%) rotate(-135deg)",
    },
  },
  disabled: {
    cursor: "var(--cursor-disabled)",
    opacity: "var(--disabled-opacity)",
  },
  detail: { marginBlockStart: space.s2, whiteSpace: "pre-wrap" },
});

export interface FlowProps {
  ref?: Ref<HTMLDivElement>;
  items: readonly { label: string; detail?: ReactNode }[];
  /** One-based so a step counter and a path can share the same value. */
  value: number | null;
  onValueChange: (value: number) => void;
  connector?: "arrow" | "line";
  disabled?: boolean;
  "aria-label"?: string;
}

export function Flow({
  ref,
  items,
  value,
  onValueChange,
  connector = "arrow",
  disabled,
  "aria-label": label,
}: FlowProps) {
  const root = useRef<HTMLDivElement>(null);
  const description = useId();
  const font = useFontSize();
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const container = root.current!;
    const measure = () => setWidth(container.clientWidth);
    const observer = new ResizeObserver(measure);
    observer.observe(container);
    // A step can already have focus by the first resize notification.
    measure();
    return () => observer.disconnect();
  }, []);
  const stacked = width < items.length * 6 * font;
  const detail = value === null ? null : items[value - 1]?.detail;
  return (
    <div ref={root} data-slot="flow" {...stylex.props(styles.root)}>
      <RadioGroup
        ref={ref}
        aria-label={label}
        {...(label && { "aria-labelledby": undefined })}
        value={value}
        disabled={disabled}
        onValueChange={(next) => {
          if (next !== null) onValueChange(next);
        }}
        {...stylex.props(styles.track, stacked && styles.stacked)}
      >
        {items.map((item, index) => {
          const step = index + 1;
          const selected = value === step;
          return (
            <FieldOption key={step}>
              <Radio.Root
                onKeyDown={allowRadioSubmit}
                value={step}
                nativeButton
                render={<ButtonPrimitive />}
                aria-label={item.label}
                aria-describedby={
                  selected && detail != null ? description : undefined
                }
                {...stylex.props(
                  styles.item,
                  readingMotion.highlight,
                  stacked && styles.row,
                  selected && styles.selected,
                  disabled && styles.disabled,
                )}
              >
                <span
                  aria-hidden="true"
                  {...stylex.props(
                    styles.index,
                    type.uiSm,
                    corner.pill,
                    selected && styles.current,
                  )}
                >
                  {step}
                </span>
                <bdi {...stylex.props(stacked && styles.rowLabel)}>
                  {item.label}
                </bdi>
                {step < items.length && (
                  <span
                    aria-hidden="true"
                    {...stylex.props(styles.line, stacked && styles.down)}
                  >
                    {connector === "arrow" && (
                      <span
                        {...stylex.props(
                          styles.arrow,
                          stacked && styles.arrowDown,
                        )}
                      />
                    )}
                  </span>
                )}
              </Radio.Root>
            </FieldOption>
          );
        })}
      </RadioGroup>
      {detail != null && (
        <div id={description} {...stylex.props(styles.detail)}>
          {detail}
        </div>
      )}
    </div>
  );
}
