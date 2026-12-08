import * as stylex from "@stylexjs/stylex";
import { useId, useRef } from "react";
import {
  color,
  corner,
  edge,
  font,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "@flame/ui/tokens.stylex";
import { vocab, Tooltip, useClampedText } from "@flame/ui";
import { reveal } from "@/ui/atoms/reveal";
import { Icon, type IconName } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";
import { ButtonPrimitive } from "@flame/ui";

const chipStyles = stylex.create({
  chip: {
    display: "inline-flex",
    maxWidth: "100%",
    height: "var(--control-height-sm)",
    borderRadius: radius.button,
    "corner-shape": "round",
    alignItems: "center",
    gap: space.s1_5,
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.border,
    paddingLeft: space.s2_5,
    paddingRight: space.s1,
    fontWeight: weight.regular,
  },
  reference: { backgroundColor: surface.accentSoft, color: color.foregroundSoft },
  attached: { backgroundColor: surface.default, color: color.muted },
  value: {
    maxWidth: "220px",
    fontFamily: font.mono,
  },
  closeBox: {
    display: "grid",
    height: space.s5,
    width: space.s5,
    flexShrink: 0,
    placeItems: "center",
    borderWidth: 0,
    backgroundColor: { default: "transparent", ":hover": surface.hover },
    color: { default: color.foregroundFaint, ":hover": color.foreground },
  },
  open: {
    display: "inline-flex",
    minWidth: 0,
    alignItems: "center",
    gap: space.s1_5,
    borderWidth: 0,
    backgroundColor: "transparent",
    padding: 0,
    color: { default: "inherit", ":hover": color.foreground },
    cursor: "default",
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  close: {
    scale: "calc(0.96 + 0.04 * var(--reveal, 1))",
    transitionProperty: "opacity, scale, background-color, color",
    transitionDuration: motion.fast,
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
  const face = (
    <>
      {icon && <Icon name={icon} size="xs" />}
      <span ref={valueRef} id={valueId} {...stylex.props(chipStyles.value, vocab.truncate)}>
        {children}
      </span>
    </>
  );
  // Keep the measured value mounted when the optional tooltip is disabled.
  return (
    <Tooltip disabled={!tooltipLabel}>
      <span
        data-slot="chip"
        data-kind={kind}
        {...stylex.props(reveal.host, chipStyles.chip, chipStyles[kind], type.uiSm)}
      >
        {onOpen ? (
          <ButtonPrimitive
            type="button"
            aria-labelledby={valueId}
            onClick={onOpen}
            {...stylex.props(chipStyles.open)}
          >
            {face}
          </ButtonPrimitive>
        ) : (
          face
        )}
        {onClose && (
          <ButtonPrimitive
            data-reveal="hover"
            type="button"
            {...stylex.props(reveal.shown, chipStyles.closeBox, corner.pill, chipStyles.close)}
            onClick={onClose}
            aria-labelledby={`${closeLabelId} ${valueId}`}
          >
            <Icon name="x" size="xs" />
            <span id={closeLabelId} className="sr-only">
              {closeLabel ?? t("common.remove")}
            </span>
          </ButtonPrimitive>
        )}
      </span>
      <Tooltip.Content>
        <>{tooltipLabel}</>
      </Tooltip.Content>
    </Tooltip>
  );
}
