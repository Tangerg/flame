import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      display: "inline-flex",
      width: "fit-content",
      flexShrink: 0,
      alignItems: "center",
      gap: "0.125rem",
      borderRadius: "calc(var(--radius) * 2)",
      paddingInline: "0.5rem",
      paddingBlock: "0.125rem",
      fontSize: ".75rem",
      lineHeight: "1.25rem",
      fontWeight: 500,
      "--chip-bg": "var(--default)",
      "--chip-fg": "currentColor",
      backgroundColor: "var(--chip-bg)",
      color: "var(--chip-fg)",
    },
  },
  label: {
    "@layer components": {
      paddingInline: "0.125rem",
    },
  },
  accent: {
    "@layer components": {
      "--chip-fg": "var(--accent-soft-foreground)",
    },
  },
  danger: {
    "@layer components": {
      "--chip-fg": "var(--danger-soft-foreground)",
    },
  },
  default: {
    "@layer components": {
      "--chip-fg": "var(--default-foreground)",
    },
  },
  success: {
    "@layer components": {
      "--chip-fg": "var(--success-soft-foreground)",
    },
  },
  warning: {
    "@layer components": {
      "--chip-fg": "var(--warning-soft-foreground)",
    },
  },
  lg: {
    "@layer components": {
      paddingInline: "0.75rem",
      paddingBlock: "0.25rem",
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
    },
  },
  sm: {
    "@layer components": {
      paddingInline: "0.25rem",
      paddingBlock: 0,
      fontSize: ".75rem",
      lineHeight: "var(--control-line-height-xs)",
    },
  },
  tertiary: {
    "@layer components": {
      "--chip-bg": "transparent",
    },
  },
  primaryAccent: {
    "@layer components": {
      "--chip-bg": "var(--accent)",
      "--chip-fg": "var(--accent-foreground)",
    },
  },
  primaryDanger: {
    "@layer components": {
      "--chip-bg": "var(--danger)",
      "--chip-fg": "var(--danger-foreground)",
    },
  },
  primarySuccess: {
    "@layer components": {
      "--chip-bg": "var(--success)",
      "--chip-fg": "var(--success-foreground)",
    },
  },
  primaryWarning: {
    "@layer components": {
      "--chip-bg": "var(--warning)",
      "--chip-fg": "var(--warning-foreground)",
    },
  },
  softAccent: {
    "@layer components": {
      "--chip-bg": "var(--accent-soft)",
      "--chip-fg": "var(--accent-soft-foreground)",
    },
  },
  softDanger: {
    "@layer components": {
      "--chip-bg": "var(--danger-soft)",
      "--chip-fg": "var(--danger-soft-foreground)",
    },
  },
  softDefault: {
    "@layer components": {
      "--chip-bg": "var(--default-soft)",
      "--chip-fg": "var(--default-soft-foreground)",
    },
  },
  softSuccess: {
    "@layer components": {
      "--chip-bg": "var(--success-soft)",
      "--chip-fg": "var(--success-soft-foreground)",
    },
  },
  softWarning: {
    "@layer components": {
      "--chip-bg": "var(--warning-soft)",
      "--chip-fg": "var(--warning-soft-foreground)",
    },
  },
});
const colorStyles = {
  accent: styles.accent,
  danger: styles.danger,
  default: styles.default,
  success: styles.success,
  warning: styles.warning,
};
const sizeStyles = {
  lg: styles.lg,
  sm: styles.sm,
  md: undefined,
};
const variantStyles = {
  secondary: undefined,
  tertiary: undefined,
  primary: {
    default: undefined,
    accent: styles.primaryAccent,
    danger: styles.primaryDanger,
    success: styles.primarySuccess,
    warning: styles.primaryWarning,
  },
  soft: {
    accent: styles.softAccent,
    danger: styles.softDanger,
    default: styles.softDefault,
    success: styles.softSuccess,
    warning: styles.softWarning,
  },
};
export interface ChipVariants {
  color?: "accent" | "danger" | "default" | "success" | "warning";
  size?: "lg" | "md" | "sm";
  variant?: "primary" | "secondary" | "soft" | "tertiary";
}
export function chipVariants({
  color = "default",
  size = "md",
  variant = "secondary",
}: ChipVariants = {}) {
  return {
    base: () =>
      stylex.props(
        styles.base,
        colorStyles[color],
        sizeStyles[size],
        variant === "tertiary" && styles.tertiary,
        variantStyles[variant]?.[color],
      ).className,
    label: () => stylex.props(styles.label).className,
  };
}
