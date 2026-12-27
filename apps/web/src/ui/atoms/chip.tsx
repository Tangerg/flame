import * as stylex from "@stylexjs/stylex";
import { useId, useRef } from "react";
import {
  color,
  corner,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "@flame/ui/tokens.stylex";
import {
  ButtonPrimitive,
  Chip as UIChip,
  Spinner,
  Tooltip,
  useClampedText,
  vocab,
  type ButtonPrimitiveProps,
} from "@flame/ui";
import { Icon, type IconName } from "@/ui/icons/index";
import { TextLink } from "@/ui/atoms/text-link";
import { useT } from "@/lib/i18n/index";

const PRESSABLE = ":has(> :is(a, button):first-child:hover)";
const PEEKED = ":has(> [data-popup-open])";

const chipStyles = stylex.create({
  chip: {
    "--chip-bg": {
      [PEEKED]: surface.defaultHover,
      "@media (hover: hover)": { [PRESSABLE]: surface.defaultHover },
    },
    maxWidth: "100%",
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    borderRadius: radius.button,
    "corner-shape": "round",
    gap: 0,
    padding: 0,
    fontWeight: weight.regular,
    outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  value: {
    display: "inline-flex",
    minWidth: 0,
    maxWidth: "240px",
    alignItems: "baseline",
    gap: space.s2,
  },
  detail: { flexShrink: 0, whiteSpace: "nowrap", color: color.muted },
  face: {
    display: "inline-flex",
    minWidth: 0,
    alignSelf: "stretch",
    alignItems: "center",
    gap: space.s1_5,
    paddingInline: space.s2_5,
    color: "inherit",
  },
  beforeClose: { paddingInlineEnd: space.s1 },
  open: {
    borderWidth: 0,
    borderRadius: "inherit",
    backgroundColor: "transparent",
    cursor: "var(--cursor-interactive)",
    textDecoration: "none",
  },
  mark: { color: color.muted },
  closeBox: {
    display: "grid",
    height: space.s6,
    width: space.s6,
    flexShrink: 0,
    placeItems: "center",
    marginInlineEnd: space.s0_5,
    borderWidth: 0,
    padding: 0,
    backgroundColor: {
      default: "transparent",
      "@media (hover: hover)": { ":hover": surface.hover },
    },
    color: { default: color.muted, "@media (hover: hover)": { ":hover": color.foreground } },
    transitionProperty: "background-color, color",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
});

interface ChipProps extends Omit<
  ButtonPrimitiveProps,
  "children" | "className" | "style" | "render" | "title"
> {
  icon: IconName;
  children: string;
  /** Keep a distinguishing size or count visible when the name is clipped. */
  detail?: string;
  /** Says what a press does. `false` leaves the chip to a popover of its own. */
  hint?: string | false;
  /** Makes the chip a link to a web page. */
  href?: string;
  failed?: boolean;
  onRemove?: () => void;
  removeLabel?: string;
}

/** One attached thing. The remaining props belong to its face, so a popover can take it as its trigger. */
export function Chip({
  icon,
  children,
  detail,
  hint,
  href,
  failed,
  onRemove,
  removeLabel,
  ...face
}: ChipProps) {
  const t = useT();
  const valueRef = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(valueRef, children);
  const tip = hint === false ? undefined : clipped ? children : hint;
  const valueId = useId();
  const closeLabelId = `${valueId}-close`;
  const closeLabel = removeLabel ?? t("common.remove");
  const content = (
    <>
      {face.isPending ? (
        <Spinner size="sm" color="current" />
      ) : (
        <span {...stylex.props(!failed && chipStyles.mark, vocab.firstLine)}>
          <Icon name={icon} size="sm" />
        </span>
      )}
      <span id={valueId} {...stylex.props(chipStyles.value)}>
        <span ref={valueRef} {...stylex.props(vocab.truncate)}>
          <bdi>{children}</bdi>
        </span>
        {detail && <span {...stylex.props(chipStyles.detail, vocab.figures)}>{detail}</span>}
      </span>
    </>
  );
  const styles = [chipStyles.face, onRemove && chipStyles.beforeClose];
  return (
    <UIChip
      variant="secondary"
      color={failed ? "danger" : "default"}
      {...stylex.props(chipStyles.chip, type.uiSm)}
    >
      <Tooltip disabled={!tip}>
        {href ? (
          <TextLink href={href} {...stylex.props(styles, chipStyles.open)}>
            {content}
          </TextLink>
        ) : face.onClick ? (
          <ButtonPrimitive
            {...face}
            aria-labelledby={valueId}
            {...stylex.props(styles, chipStyles.open)}
          >
            {content}
          </ButtonPrimitive>
        ) : (
          <span {...stylex.props(styles)}>{content}</span>
        )}
        <Tooltip.Content>{tip}</Tooltip.Content>
      </Tooltip>
      {onRemove && (
        <Tooltip>
          <ButtonPrimitive
            {...stylex.props(chipStyles.closeBox, corner.pill)}
            onClick={onRemove}
            aria-labelledby={`${closeLabelId} ${valueId}`}
          >
            <Icon name="x" size="xs" />
            <span id={closeLabelId} className="sr-only">
              {closeLabel}
            </span>
          </ButtonPrimitive>
          <Tooltip.Content>{closeLabel}</Tooltip.Content>
        </Tooltip>
      )}
    </UIChip>
  );
}
