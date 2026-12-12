import * as stylex from "@stylexjs/stylex";
import { useId, useRef } from "react";
import {
  color,
  corner,
  font,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "@flame/ui/tokens.stylex";
import { ButtonPrimitive, Chip as UIChip, Tooltip, useClampedText, vocab } from "@flame/ui";
import { reveal } from "@/ui/atoms/reveal";
import { Icon, type IconName } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";

const chipStyles = stylex.create({
  chip: {
    maxWidth: "100%",
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    borderRadius: radius.button,
    "corner-shape": "round",
    gap: space.s1_5,
    paddingBlock: 0,
    paddingInlineStart: space.s2_5,
    paddingInlineEnd: space.s1,
    fontWeight: weight.regular,
    outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
  },
  value: {
    maxWidth: "220px",
    fontFamily: font.mono,
  },
  closeBox: {
    display: "grid",
    height: space.s6,
    width: space.s6,
    flexShrink: 0,
    placeItems: "center",
    borderWidth: 0,
    padding: 0,
    backgroundColor: {
      default: "transparent",
      "@media (hover: hover)": { ":hover": surface.defaultHover },
    },
    color: { default: color.muted, "@media (hover: hover)": { ":hover": color.foreground } },
    transitionProperty: "opacity, background-color, color",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  face: {
    display: "inline-flex",
    minWidth: 0,
    alignSelf: "stretch",
    alignItems: "center",
    gap: space.s1_5,
  },
  open: {
    borderWidth: 0,
    backgroundColor: "transparent",
    padding: 0,
    color: {
      default: color.foregroundSoft,
      "@media (hover: hover)": { ":hover": color.foreground },
    },
    cursor: "var(--cursor-interactive)",
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
});

interface Props {
  icon?: IconName;
  children: string;
  title?: string;
  onClose?: () => void;
  onOpen?: () => void;
  kind?: "reference" | "attached";
  closeLabel?: string;
}

export function Chip({
  icon,
  children,
  title,
  onClose,
  onOpen,
  kind = "reference",
  closeLabel,
}: Props) {
  const t = useT();
  const valueRef = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(valueRef, children);
  const tooltipLabel = clipped ? children : title;
  const valueId = useId();
  const closeLabelId = `${valueId}-close`;
  const removeLabel = closeLabel ?? t("common.remove");
  const face = (
    <>
      {icon && <Icon name={icon} size="xs" />}
      <UIChip.Label ref={valueRef} id={valueId} {...stylex.props(chipStyles.value, vocab.truncate)}>
        {children}
      </UIChip.Label>
    </>
  );
  return (
    <UIChip
      variant={kind === "reference" ? "soft" : "secondary"}
      color={kind === "reference" ? "accent" : "default"}
      data-kind={kind}
      {...stylex.props(reveal.host, chipStyles.chip, type.uiSm)}
    >
      <Tooltip disabled={!tooltipLabel}>
        {onOpen ? (
          <ButtonPrimitive
            type="button"
            aria-labelledby={valueId}
            onClick={onOpen}
            {...stylex.props(chipStyles.face, chipStyles.open)}
          >
            {face}
          </ButtonPrimitive>
        ) : (
          <span {...stylex.props(chipStyles.face)}>{face}</span>
        )}
        <Tooltip.Content>
          <>{tooltipLabel}</>
        </Tooltip.Content>
      </Tooltip>
      {onClose && (
        <Tooltip>
          <ButtonPrimitive
            data-reveal="hover"
            type="button"
            {...stylex.props(reveal.shown, chipStyles.closeBox, corner.pill)}
            onClick={onClose}
            aria-labelledby={`${closeLabelId} ${valueId}`}
          >
            <Icon name="x" size="xs" />
            <span id={closeLabelId} className="sr-only">
              {removeLabel}
            </span>
          </ButtonPrimitive>
          <Tooltip.Content>{removeLabel}</Tooltip.Content>
        </Tooltip>
      )}
    </UIChip>
  );
}
