import * as stylex from "@stylexjs/stylex";
import { type StyleXArray, type StyleXStyles } from "@stylexjs/stylex";
import { type ReactNode } from "react";
import {
  FIELD_SIZE,
  FIELD_SURFACE,
  vocab,
  ButtonPrimitive,
  type ButtonPrimitiveProps,
} from "@flame/ui";
import { clsx } from "clsx";
import { color, space, type, weight } from "@flame/ui/tokens.stylex";
import { Icon } from "@/ui/icons/index";

const styles = stylex.create({
  trigger: {
    display: "inline-flex",
    width: "fit-content",
    minWidth: "var(--select-min-width)",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    textAlign: "start",
    fontWeight: weight.regular,
  },
  label: {
    minWidth: 0,
    flex: 1,
  },
  withDetail: { gap: space.s1_5 },
  detail: { minInlineSize: 0, maxInlineSize: "45%", color: color.fgMuted },
  chevronInk: { flexShrink: 0, color: color.fgFaint },
});

interface SelectTriggerProps extends Omit<
  ButtonPrimitiveProps,
  "children" | "aria-label" | "aria-labelledby"
> {
  label: string;
  purpose: string;
  leading?: ReactNode;
  detail?: string;
  styles?: StyleXArray<StyleXStyles | null | false>;
}

export function SelectTrigger({
  label,
  purpose,
  leading: lead,
  detail,
  styles: extra,
  className,
  ...props
}: SelectTriggerProps) {
  const styled = stylex.props(
    FIELD_SURFACE.face,
    FIELD_SURFACE.trigger,
    FIELD_SIZE.md,
    styles.trigger,
    type.uiMd,
    Boolean(detail) && styles.withDetail,
    extra,
  );
  return (
    <ButtonPrimitive
      {...props}
      type={props.type ?? "button"}
      aria-label={detail ? `${label}, ${detail}, ${purpose}` : `${label}, ${purpose}`}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {lead}
      <span title={label} {...stylex.props(styles.label, vocab.truncate)}>
        {label}
      </span>
      {detail && (
        <span title={detail} {...stylex.props(styles.detail, type.uiXs, vocab.truncate)}>
          {detail}
        </span>
      )}
      <Icon name="chevron-down" size="xs" {...stylex.props(styles.chevronInk)} />
    </ButtonPrimitive>
  );
}
