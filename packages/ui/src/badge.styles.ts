import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  anchor: {
    "@layer components": {
      position: "relative",
      display: "inline-flex",
      flexShrink: 0,
    },
  },
  base: {
    "@layer components": {
      display: "inline-flex",
      flexShrink: 0,
      alignItems: "center",
      justifyContent: "center",
      gap: "0.125rem",
      fontWeight: 500,
      minHeight: "1.75rem",
      minWidth: "1.75rem",
      borderRadius: "calc(var(--radius) * 3)",
      fontSize: ".75rem",
      lineHeight: "1.34",
      "--badge-bg": "var(--default)",
      "--badge-fg": "var(--default-foreground)",
      "--badge-border": "var(--background)",
      backgroundColor: "var(--badge-bg)",
      color: "var(--badge-fg)",
      borderWidth: 1,
      borderStyle: "solid",
      borderColor: "var(--badge-border)",
      backgroundClip: "padding-box",
    },
  },
  label: {
    "@layer components": {
      paddingInline: "0.125rem",
    },
  },
  accent: {
    "@layer components": {
      "--badge-fg": "var(--accent-soft-foreground)",
    },
  },
  danger: {
    "@layer components": {
      "--badge-fg": "var(--danger-soft-foreground)",
    },
  },
  default: {
    "@layer components": {
      "--badge-fg": "var(--default-foreground)",
    },
  },
  success: {
    "@layer components": {
      "--badge-fg": "var(--success-soft-foreground)",
    },
  },
  warning: {
    "@layer components": {
      "--badge-fg": "var(--warning-soft-foreground)",
    },
  },
  bottomLeft: {
    "@layer components": {
      position: "absolute",
      bottom: 0,
      left: 0,
      transform: "translate(-25%, 25%)",
    },
  },
  bottomRight: {
    "@layer components": {
      position: "absolute",
      right: 0,
      bottom: 0,
      transform: "translate(25%, 25%)",
    },
  },
  topLeft: {
    "@layer components": {
      position: "absolute",
      top: 0,
      left: 0,
      transform: "translate(-25%, -25%)",
    },
  },
  topRight: {
    "@layer components": {
      position: "absolute",
      top: 0,
      right: 0,
      transform: "translate(25%, -25%)",
    },
  },
  lg: {
    "@layer components": {
      minHeight: "2rem",
      minWidth: "2rem",
      borderRadius: "calc(var(--radius) * 2)",
      fontSize: ".875rem",
      lineHeight: "1.43",
    },
  },
  sm: {
    "@layer components": {
      minHeight: "1rem",
      minWidth: "1rem",
      borderRadius: "calc(var(--radius) * 1.5)",
      fontSize: "10px",
      lineHeight: "1.34",
    },
  },
  primaryAccent: {
    "@layer components": {
      "--badge-bg": "var(--accent)",
      "--badge-fg": "var(--accent-foreground)",
    },
  },
  primaryDanger: {
    "@layer components": {
      "--badge-bg": "var(--danger)",
      "--badge-fg": "var(--danger-foreground)",
    },
  },
  primaryDefault: {
    "@layer components": {
      "--badge-bg": "var(--default)",
      "--badge-fg": "var(--default-foreground)",
    },
  },
  primarySuccess: {
    "@layer components": {
      "--badge-bg": "var(--success)",
      "--badge-fg": "var(--success-foreground)",
    },
  },
  primaryWarning: {
    "@layer components": {
      "--badge-bg": "var(--warning)",
      "--badge-fg": "var(--warning-foreground)",
    },
  },
  softAccent: {
    "@layer components": {
      "--badge-bg": "var(--accent-soft)",
      "--badge-fg": "var(--accent-soft-foreground)",
    },
  },
  softDanger: {
    "@layer components": {
      "--badge-bg": "var(--danger-soft)",
      "--badge-fg": "var(--danger-soft-foreground)",
    },
  },
  softDefault: {
    "@layer components": {
      "--badge-bg": "var(--default-soft)",
      "--badge-fg": "var(--default-soft-foreground)",
    },
  },
  softSuccess: {
    "@layer components": {
      "--badge-bg": "var(--success-soft)",
      "--badge-fg": "var(--success-soft-foreground)",
    },
  },
  softWarning: {
    "@layer components": {
      "--badge-bg": "var(--warning-soft)",
      "--badge-fg": "var(--warning-soft-foreground)",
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
const placementStyles = {
  "bottom-left": styles.bottomLeft,
  "bottom-right": styles.bottomRight,
  "top-left": styles.topLeft,
  "top-right": styles.topRight,
};
const sizeStyles = {
  lg: styles.lg,
  sm: styles.sm,
  md: undefined,
};
const variantStyles = {
  secondary: undefined,
  primary: {
    accent: styles.primaryAccent,
    danger: styles.primaryDanger,
    default: styles.primaryDefault,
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
export interface BadgeVariants {
  color?: "accent" | "danger" | "default" | "success" | "warning";
  placement?: "bottom-left" | "bottom-right" | "top-left" | "top-right";
  size?: "lg" | "md" | "sm";
  variant?: "primary" | "secondary" | "soft";
}
export function badgeVariants({
  color = "default",
  placement = "top-right",
  size = "md",
  variant = "primary",
}: BadgeVariants = {}) {
  return {
    anchor: () => stylex.props(styles.anchor).className,
    base: () =>
      stylex.props(
        styles.base,
        colorStyles[color],
        placementStyles[placement],
        sizeStyles[size],
        variantStyles[variant]?.[color],
      ).className,
    label: () => stylex.props(styles.label).className,
  };
}
