import * as stylex from "@stylexjs/stylex";
import { type StyleXArray, type StyleXStyles } from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { vocab, ButtonPrimitive, selectVariants, type ButtonPrimitiveProps } from "@flame/ui";
import { clsx } from "clsx";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { Icon } from "@/ui/icons/index";

// A picker opens its own catalog popover, so the trigger wears HeroUI's select trigger without
// a Select around it.
const slots = selectVariants({ variant: "secondary" });

const styles = stylex.create({
  trigger: {
    minWidth: "var(--select-min-width)",
    alignItems: "center",
    gap: space.s2,
  },
  withDetail: { gap: space.s1_5 },
  value: { minWidth: 0 },
  detail: { minInlineSize: 0, maxInlineSize: "45%", color: color.muted },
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
  const expanded = props["aria-expanded"];
  const styled = stylex.props(styles.trigger, Boolean(detail) && styles.withDetail, extra);
  return (
    <ButtonPrimitive
      {...props}
      type={props.type ?? "button"}
      aria-label={detail ? `${label}, ${detail}, ${purpose}` : `${label}, ${purpose}`}
      data-slot="select-trigger"
      className={clsx(slots.trigger(), styled.className, className)}
      style={styled.style}
    >
      {lead}
      <span
        title={label}
        className={clsx(slots.value(), stylex.props(styles.value, vocab.truncate).className)}
      >
        {label}
      </span>
      {detail && (
        <span title={detail} {...stylex.props(styles.detail, type.uiXs, vocab.truncate)}>
          {detail}
        </span>
      )}
      <span
        data-slot="select-indicator"
        className={slots.indicator(expanded === true || expanded === "true")}
      >
        <Icon name="chevron-down" size="sm" />
      </span>
    </ButtonPrimitive>
  );
}
