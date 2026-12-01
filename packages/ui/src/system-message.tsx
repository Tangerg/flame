import * as stylex from "@stylexjs/stylex";
import { type ComponentProps, type ReactNode } from "react";
import { clsx } from "clsx";
import { Alert, CircleCheck, CircleInfo, CircleX } from "@flame/icons/react";
import {
  color,
  layout,
  leading,
  radius,
  space,
  surface,
  type,
} from "./tokens.stylex";
import { Icon, type IconGlyph } from "./font-scale";
import { Button, type ButtonProps } from "./button";
type SystemMessageVariant = "info" | "warning" | "error" | "success";

type SystemMessageShape = "sentence" | "form";

const styles = stylex.create({
  banner: {
    display: "flex",
    flexWrap: "wrap",
    minWidth: 0,
    gap: layout.contentGap,
    borderRadius: radius.lg,
    paddingInline: layout.contentGap,
  },
  sentence: { alignItems: "center", paddingBlock: space.s2 },
  form: { alignItems: "flex-start", paddingBlock: space.s2_5 },
  // The wash and the glyph carry the tone; the message stays in the banners' reading ink.
  info: { backgroundColor: surface.infoWash },
  warning: { backgroundColor: surface.warningWash },
  error: { backgroundColor: surface.negativeWash },
  success: { backgroundColor: surface.successWash },
  infoInk: { color: color.info },
  warningInk: { color: color.warning },
  errorInk: { color: color.negative },
  successInk: { color: color.success },
  body: {
    display: "flex",
    minWidth: 0,
    flex: "1 1 14rem",
    alignItems: "flex-start",
    gap: layout.contentGap,
    lineHeight: leading.body,
  },
  glyph: {
    display: "flex",
    height: "1lh",
    flexShrink: 0,
    alignItems: "center",
    justifyContent: "center",
  },
  copy: {
    minWidth: 0,
    flex: 1,
    overflowWrap: "anywhere",
    whiteSpace: "pre-wrap",
    color: color.fgSoft,
  },
  action: { maxWidth: "100%", marginInlineStart: "auto" },
});

const TONE = {
  info: styles.info,
  warning: styles.warning,
  error: styles.error,
  success: styles.success,
} as const;

const INK = {
  info: styles.infoInk,
  warning: styles.warningInk,
  error: styles.errorInk,
  success: styles.successInk,
} as const;

const DEFAULT_ICON: Record<SystemMessageVariant, IconGlyph> = {
  info: CircleInfo,
  warning: Alert,
  error: CircleX,
  success: CircleCheck,
};

type SystemMessageProps = ComponentProps<"div"> & {
  variant?: SystemMessageVariant;
  shape?: SystemMessageShape;
  icon?: IconGlyph;
  hideIcon?: boolean;
  action?: {
    label: string;
    onClick?: () => void;
    variant?: ButtonProps["variant"];
    pending?: ButtonProps["pending"];
  };
  children: ReactNode;
};

export function SystemMessage({
  variant = "info",
  shape = "sentence",
  icon,
  hideIcon = false,
  action,
  className,
  children,
  ...props
}: SystemMessageProps) {
  const glyph = icon ?? DEFAULT_ICON[variant];
  const role =
    variant === "error" || variant === "warning" ? "alert" : "status";
  const styled = stylex.props(styles.banner, styles[shape], TONE[variant]);

  return (
    <div
      role={role}
      {...styled}
      className={clsx(styled.className, className)}
      {...props}
    >
      <div {...stylex.props(styles.body)}>
        {!hideIcon && (
          <span {...stylex.props(styles.glyph, INK[variant])}>
            <Icon glyph={glyph} size="md" />
          </span>
        )}
        <div
          data-slot="system-message-copy"
          {...stylex.props(styles.copy, type.uiMd)}
        >
          {children}
        </div>
      </div>
      {action && (
        <Button
          variant={action.variant ?? "soft"}
          size="sm"
          styles={styles.action}
          pending={action.pending}
          onClick={action.onClick}
        >
          {action.label}
        </Button>
      )}
    </div>
  );
}
