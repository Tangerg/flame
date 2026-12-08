import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      display: "flex",
      width: "100%",
      flexDirection: "row",
      alignItems: "flex-start",
      justifyContent: "flex-start",
      gap: "1rem",
      backgroundColor: "var(--surface)",
      paddingInline: "1rem",
      paddingBlock: "0.75rem",
      boxShadow: "var(--surface-shadow)",
      borderRadius: "min(32px, var(--radius-3xl))",
      flexWrap: "wrap",
      flexShrink: {
        ":where(*) > .button": 0,
        ':where(*) > [data-slot="button"]': "0",
      },
    },
  },
  content: {
    "@layer components": {
      display: "flex",
      height: "auto",
      flexGrow: 1,
      flexDirection: "column",
      alignItems: "flex-start",
      flex: "1 1 0",
      minWidth: "min(12rem, 100%)",
      overflowWrap: "anywhere",
    },
  },
  description: {
    "@layer components": {
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      color: "var(--muted)",
    },
  },
  indicator: {
    "@layer components": {
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      padding: "0.25rem",
      userSelect: "none",
      boxSizing: {
        ':where(*) [data-slot="alert-default-icon"]': "content-box",
      },
      width: {
        ':where(*) [data-slot="alert-default-icon"]': "1rem",
      },
      height: {
        ':where(*) [data-slot="alert-default-icon"]': "1rem",
      },
      color: "var(--alert-ink, var(--foreground))",
    },
  },
  title: {
    "@layer components": {
      fontSize: ".875rem",
      lineHeight: "1.5rem",
      fontWeight: 500,
      color: "var(--alert-ink, var(--foreground))",
    },
  },
  accent: {
    "@layer components": {
      "--alert-ink": "var(--accent-soft-foreground)",
    },
  },
  danger: {
    "@layer components": {
      "--alert-ink": "var(--danger-soft-foreground)",
    },
  },
  default: {
    "@layer components": {
      "--alert-ink": "var(--foreground)",
    },
  },
  success: {
    "@layer components": {
      "--alert-ink": "var(--success-soft-foreground)",
    },
  },
  warning: {
    "@layer components": {
      "--alert-ink": "var(--warning-soft-foreground)",
    },
  },
});
const statusStyles = {
  accent: styles.accent,
  danger: styles.danger,
  default: styles.default,
  success: styles.success,
  warning: styles.warning,
};
export interface AlertVariants {
  status?: "accent" | "danger" | "default" | "success" | "warning";
}
export function alertVariants({ status = "default" }: AlertVariants = {}) {
  return {
    base: () => stylex.props(styles.base, statusStyles[status]).className,
    content: () => stylex.props(styles.content).className,
    description: () => stylex.props(styles.description).className,
    indicator: () => stylex.props(styles.indicator).className,
    title: () => stylex.props(styles.title).className,
  };
}
