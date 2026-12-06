import * as stylex from "@stylexjs/stylex";
import type { StyleXArray, StyleXStyles } from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { clsx as cn } from "clsx";
import {
  color,
  corner,
  edge,
  face,
  font,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import { ButtonPrimitive } from "./button-primitive";
import { type ButtonPrimitiveProps } from "./button-primitive";
import { toneInk } from "./tone-ink";

type ButtonVariant = keyof typeof VARIANT;

export type ButtonTone = "negative" | "warning" | "accent" | "success";

const inset = (step: string) => `calc(${step} - var(--control-edge-width))`;
const INSET_XS = inset(space.s2);
const INSET_SM = inset(space.s2);
const INSET_MD = inset(space.s2_5);
const INSET_LG = inset(space.s3);

const activitySweep = stylex.keyframes({
  from: { transform: "translateX(0)" },
  to: { transform: "translateX(100%)" },
});

const styles = stylex.create({
  base: {
    display: "inline-flex",
    justifySelf: "start",
    width: "fit-content",
    "corner-shape": "round",
    maxWidth: "100%",
    flexShrink: 0,
    alignItems: "center",
    justifyContent: "center",
    gap: space.s1_5,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: "transparent",
    fontFamily: font.sans,
    fontWeight: weight.medium,
    lineHeight: leading.snug,
    transitionProperty:
      "background-color, border-color, color, opacity, scale, translate, text-decoration-color",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },

  pending: { position: "relative", cursor: "progress" },
  activity: {
    position: "absolute",
    insetInline: 0,
    insetBlockEnd: 0,
    marginInline: "auto",
    inlineSize: space.s4,
    maxInlineSize: "50%",
    blockSize: space.s0_5,
    overflow: "hidden",
    borderRadius: radius.button,
    backgroundColor: "color-mix(in oklab, currentColor 32%, transparent)",
    pointerEvents: "none",
    "::after": {
      content: "",
      display: "block",
      inlineSize: "50%",
      blockSize: "100%",
      borderBlockStart: `solid ${space.s0_5} currentColor`,
      animationName: {
        default: activitySweep,
        "@media (prefers-reduced-motion: reduce)": "none",
        ":is([data-motion='off'] *)": "none",
      },
      animationDuration: "calc(650ms * var(--motion-scale, 1))",
      animationIterationCount: "infinite",
      animationTimingFunction: motion.easeState,
      animationDirection: "alternate",
    },
  },

  xs: {
    minHeight: "max(var(--control-height-xs), var(--control-target-min))",
    borderRadius: radius.button,
    paddingBlock: space.s0_5,
    paddingInline: INSET_XS,
    "--button-inset": INSET_XS,
  },
  sm: {
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    borderRadius: radius.button,
    paddingBlock: space.s0_5,
    paddingInline: INSET_SM,
    "--button-inset": INSET_SM,
  },
  md: {
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
    borderRadius: radius.button,
    paddingBlock: space.s0_5,
    paddingInline: INSET_MD,
    "--button-inset": INSET_MD,
  },
  lg: {
    minHeight: "max(var(--control-height-lg), var(--control-target-min))",
    borderRadius: radius.button,
    paddingBlock: space.s0_5,
    paddingInline: INSET_LG,
    "--button-inset": INSET_LG,
  },
  iconXs: {
    height: "var(--control-height-xs)",
    width: "var(--control-height-xs)",
    borderRadius: radius.button,
    padding: 0,
  },
  iconSm: {
    height: "var(--control-height-sm)",
    width: "var(--control-height-sm)",
    borderRadius: radius.button,
    padding: 0,
  },
  iconMd: {
    height: "var(--control-height-md)",
    width: "var(--control-height-md)",
    borderRadius: radius.button,
    padding: 0,
  },
  iconLg: {
    height: "var(--control-height-lg)",
    width: "var(--control-height-lg)",
    borderRadius: radius.button,
    padding: 0,
  },
  iconXl: {
    height: "var(--control-height-xl)",
    width: "var(--control-height-xl)",
    borderRadius: radius.button,
    padding: 0,
  },

  press: {
    scale: {
      default: null,
      ":active": "var(--press-scale)",
      ':is(:disabled, [aria-disabled="true"], [data-disabled]):active': 1,
    },
  },
  nudge: {
    translate: {
      default: null,
      ":active": "0 0.5px",
      ':is(:disabled, [aria-disabled="true"], [data-disabled]):active': null,
    },
  },

  ghost: {
    // A borderless button that starts a column (a layout sets --ghost-hang: 1)
    // keeps its label on the column edge; its hover fill bleeds instead. It is
    // shifted, not given a negative margin, so its group keeps its own width.
    position: { default: null, ":first-child": "relative" },
    insetInlineStart: {
      default: null,
      ":first-child":
        "calc(-1 * var(--ghost-hang, 0) * var(--button-inset, 0px))",
    },
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.hover,
      },
      ":is([data-chrome-focus]):focus-visible": surface.hover,
      ':is([data-popup-open][aria-expanded="true"])': surface.selected,
      ':is([data-popup-open][aria-expanded="true"]):hover:not(:disabled, [aria-disabled=true], [data-disabled])':
        {
          "@media (hover: hover)": surface.selectedHover,
        },
    },
    color: {
      default: color.fgMuted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.fg,
      },
      ':is([data-popup-open][aria-expanded="true"])': color.fg,
    },
  },
  soft: {
    backgroundColor: {
      default: surface.surface2,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.surface3,
      },
    },
    color: {
      default: color.fgSoft,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.fg,
      },
    },
  },
  outline: {
    borderColor: surface.fieldStrong,
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.hover,
      },
    },
    color: {
      default: color.fgSoft,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.fg,
      },
    },
  },
  primary: {
    backgroundColor: {
      default: surface.ctaFill,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.ctaHover,
      },
      ':is(:disabled, [aria-disabled="true"], [data-disabled]):not([data-pending])':
        surface.surface2,
    },
    color: {
      default: color.ctaText,
      ':is(:disabled, [aria-disabled="true"], [data-disabled]):not([data-pending])':
        color.fgFaint,
    },
    opacity: {
      default: null,
      ':is(:disabled, [aria-disabled="true"], [data-disabled])': 1,
    },
  },
  wash: { backgroundColor: "transparent" },
  washNegative: {
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.negativeWash,
      },
    },
    color: color.negative,
  },
  washWarning: {
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.warningWash,
      },
    },
    color: color.warning,
  },
  tonal: { fontWeight: weight.semibold },
  tonalNegative: {
    backgroundColor: {
      default: surface.negativeWash,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.negativeBadge,
      },
    },
    color: color.negative,
  },
  tonalWarning: {
    backgroundColor: {
      default: surface.warningWash,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.warningBadge,
      },
    },
    color: color.warning,
  },
  media: { backgroundColor: surface.mediaScrim, color: color.onMedia },
  mediaTray: {
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": "color-mix(in srgb, currentColor 12%, transparent)",
      },
    },
    color: color.onMedia,
  },
  raised: {
    borderWidth: 0,
    backgroundColor: {
      default: surface.canvas,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.surface2,
      },
    },
    color: {
      default: color.fgSoft,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.fg,
      },
    },
    boxShadow: "var(--shadow-raised)",
  },
  bare: {
    height: "auto",
    minHeight: "var(--control-target-min)",
    justifyContent: "flex-start",
    borderRadius: 0,
    borderWidth: 0,
    backgroundColor: "transparent",
    paddingInline: 0,
    paddingBlock: 0,
    // anywhere would shrink auto table columns below whole words.
    overflowWrap: "break-word",
    lineHeight: "inherit",
    fontWeight: weight.regular,
  },
  link: {
    position: "relative",
    display: "inline-block",
    cursor: "pointer",
    whiteSpace: "normal",
    color: {
      default: color.fg,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.fgSoft,
      },
    },
    textDecorationLine: "underline",
    textDecorationColor: color.fgFaint,
    textDecorationStyle: "dotted",
    textDecorationThickness: "1px",
    textUnderlineOffset: "4px",
    "::after": { content: "", position: "absolute", inset: "-4px -8px" },
  },

  chip: { color: color.fgSoft },
  chipSm: { paddingInline: inset(space.s1_5) },
  chipMd: { paddingInline: inset(space.s2) },

  quiet: { color: color.fgFaint },
  quietAccent: {
    color: {
      default: color.fgFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.accentText,
      },
    },
  },
  quietNegative: {
    color: {
      default: color.fgFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.negative,
      },
    },
  },
  quietSuccess: {
    color: {
      default: color.fgFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.success,
      },
    },
  },
  quietWarning: {
    color: {
      default: color.fgFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.warning,
      },
    },
  },

  fill: { flexGrow: 1, flexShrink: 1, flexBasis: 0, minWidth: 0 },

  active: {
    backgroundColor: {
      default: surface.selected,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": surface.selectedHover,
      },
    },
    color: color.fg,
  },

  row: {
    width: "100%",
    justifyContent: "flex-start",
    borderRadius: radius.row,
    fontWeight: weight.regular,
  },

  joined: { alignSelf: "stretch", height: "auto" },
  joinStart: { borderTopRightRadius: 0, borderBottomRightRadius: 0 },
  joinEnd: {
    position: "relative",
    marginLeft: "-1px",
    borderTopLeftRadius: 0,
    borderBottomLeftRadius: 0,
    "::before": {
      content: "",
      pointerEvents: "none",
      position: "absolute",
      insetBlock: space.s1_5,
      left: 0,
      width: "1px",
      backgroundColor: surface.joinSeam,
    },
  },
});

const SIZE = {
  xs: [styles.xs, type.uiSm],
  sm: [styles.sm, type.uiMd],
  md: [styles.md, type.uiMd],
  lg: [styles.lg, type.uiMd],
  "icon-xs": [styles.iconXs, type.uiSm],
  "icon-sm": [styles.iconSm, type.uiMd],
  "icon-md": [styles.iconMd, type.uiMd],
  "icon-lg": [styles.iconLg, type.uiMd],
  "icon-xl": [styles.iconXl, type.uiMd],
} as const;

const VARIANT = {
  ghost: styles.ghost,
  soft: styles.soft,
  outline: styles.outline,
  primary: styles.primary,
  wash: styles.wash,
  tonal: styles.tonal,
  media: styles.media,
  mediaTray: styles.mediaTray,
  raised: styles.raised,
  bare: styles.bare,
  link: [styles.bare, styles.link],
} as const;

const TONAL = {
  negative: styles.tonalNegative,
  warning: styles.tonalWarning,
} as const;
const WASH = {
  negative: styles.washNegative,
  warning: styles.washWarning,
} as const satisfies Record<keyof typeof TONAL, unknown>;

const PRESS = { scale: styles.press, nudge: styles.nudge, none: null } as const;

const JOIN = { start: styles.joinStart, end: styles.joinEnd } as const;

const QUIET_TONE = {
  negative: styles.quietNegative,
  warning: styles.quietWarning,
  accent: styles.quietAccent,
  success: styles.quietSuccess,
} as const satisfies Record<ButtonTone, unknown>;

const CHIP_INSET = { sm: styles.chipSm, md: styles.chipMd } as const;

export type ButtonSize = keyof typeof SIZE;

export interface ButtonVariants {
  variant?: ButtonVariant;
  size?: ButtonSize;
  tone?: ButtonTone;
  press?: "scale" | "nudge" | "none";
  join?: "start" | "end";
  round?: boolean;
  chip?: boolean;
  quiet?: boolean;
  shape?: "control" | "row";
  active?: boolean;
  flex?: "none" | "fill";
  face?: "text" | "mono";
}

// Only tonal and wash fills carry a tone; every variant tints its ink.
function isFillTone(tone: ButtonTone): tone is keyof typeof TONAL {
  return Object.hasOwn(TONAL, tone);
}

function tonedFill(variant: ButtonVariant, tone: ButtonTone) {
  if (!isFillTone(tone)) return null;
  if (variant === "tonal") return TONAL[tone];
  return variant === "wash" ? WASH[tone] : null;
}

function pressFor({
  variant,
  chip,
  shape,
  round,
  join,
}: ButtonVariants): "scale" | "nudge" | "none" {
  if (join || variant === "link" || variant === "bare") return "none";
  if (round && variant === "primary") return "nudge";
  return chip || shape === "row" ? "none" : "scale";
}

export function dress({
  variant = "ghost",
  size = "md",
  tone,
  press,
  join,
  round,
  chip,
  quiet,
  shape,
  active,
  flex,
  face: textFace,
}: ButtonVariants) {
  const pressStep = press ?? pressFor({ variant, chip, shape, round, join });
  return [
    styles.base,
    tone && toneInk[tone],
    SIZE[size],
    PRESS[pressStep],
    round && corner.pill,
    join && [styles.joined, JOIN[join]],
    VARIANT[variant],
    tone && tonedFill(variant, tone),
    chip && chipStyles(size),
    quiet && [styles.quiet, tone && QUIET_TONE[tone]],
    active && styles.active,
    shape === "row" && styles.row,
    flex === "fill" && styles.fill,
    textFace && face[textFace],
  ];
}

// A chip insets its label only at the sizes it is designed for.
function chipStyles(size: ButtonSize) {
  if (size !== "sm" && size !== "md") return styles.chip;
  return [styles.chip, CHIP_INSET[size], size === "md" ? type.uiMd : type.uiSm];
}

export type ButtonProps = Omit<
  ButtonPrimitiveProps,
  "children" | "data-slot" | "data-variant"
> &
  ButtonVariants & {
    children?: ReactNode;
    styles?: StyleXArray<StyleXStyles | null | false>;
  };

export function Button({
  variant = "ghost",
  size,
  tone,
  press,
  join,
  round,
  chip,
  quiet,
  shape,
  active,
  flex,
  face: textFace,
  styles: extra,
  className,
  children,
  ref,
  pending,
  ...props
}: ButtonProps) {
  const styled = stylex.props(
    dress({
      variant,
      size,
      tone,
      press,
      join,
      round,
      chip,
      quiet,
      shape,
      active,
      flex,
      face: textFace,
    }),
    pending && styles.pending,
    extra,
  );
  return (
    <ButtonPrimitive
      {...props}
      ref={ref}
      pending={pending}
      data-slot="button"
      data-variant={variant}
      data-active={active ? "" : undefined}
      data-focus-outset={variant === "primary" ? "" : undefined}
      {...styled}
      className={cn(styled.className, className)}
    >
      {children}
      {pending && (
        <span
          aria-hidden="true"
          data-slot="button-activity"
          {...stylex.props(styles.activity)}
        />
      )}
    </ButtonPrimitive>
  );
}
