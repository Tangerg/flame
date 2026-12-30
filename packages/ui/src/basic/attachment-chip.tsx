import { X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useState, type ReactElement } from "react";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { Chip } from "./chip";
import { Disclosure } from "./disclosure";
import { Icon, type IconGlyph } from "./font-scale";
import { isImeKey } from "../keyboard";
import { Popover } from "./popover";
import { ScrollRegion } from "./scroll-region";
import { Spinner } from "./spinner";
import {
  color,
  corner,
  face,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { Tooltip, useClampedText } from "./tooltip";
import { vocab } from "../vocabulary";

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
    color: {
      default: color.muted,
      "@media (hover: hover)": { ":hover": color.foreground },
    },
    transitionProperty: "background-color, color",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
});
const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    width: "max-content",
    maxWidth: "min(24rem, var(--available-width))",
    maxHeight: "min(16rem, var(--available-height))",
    overflow: "hidden",
  },
  codeCard: { maxWidth: "min(36rem, var(--available-width))" },
  quoteCard: { width: "24rem", maxHeight: "var(--available-height)" },
  quote: {
    maxHeight: "16rem",
    minHeight: 0,
    paddingBlockEnd: space.s1,
    tabSize: "6em",
  },
  details: {
    flexShrink: 0,
    paddingInline: space.s4,
    paddingBlockEnd: space.s2,
  },
  notes: {
    maxHeight: "min(12rem, 0.42 * var(--available-height))",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    color: color.foregroundSoft,
    lineHeight: leading.body,
  },
  origin: {
    flexShrink: 0,
    paddingBlockStart: space.s3,
    paddingInline: space.s4,
    color: color.muted,
  },
  text: {
    paddingBlock: space.s3,
    paddingInline: space.s4,
    color: color.foregroundSoft,
    lineHeight: leading.body,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  code: {
    lineHeight: leading.relaxed,
  },
  underOrigin: { paddingBlockStart: space.s1_5 },
});

interface Preview {
  text: string;
  origin?: string;
  code?: boolean;
  details?: { label: string; text: string };
}

type Activation =
  | {
      href: string;
      preview?: never;
      onOpen?: never;
    }
  | (Pick<
      ButtonPrimitiveProps,
      "onKeyDownCapture" | "onPointerDownCapture" | "isPending"
    > & {
      href?: never;
      preview?: Preview;
      onOpen?(trigger: HTMLElement): void;
    });

export type AttachmentChipProps = Activation & {
  icon: IconGlyph;
  children: string;
  detail?: string;
  hint?: string;
  failed?: boolean;
  remove?: { label: string; onClick(): void };
};

export function AttachmentChip({
  icon,
  children,
  detail,
  hint,
  failed,
  remove,
  ...action
}: AttachmentChipProps) {
  const valueId = useId();
  const closeLabelId = valueId + "-close";
  const valueRef = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(valueRef, children);
  const tip = clipped ? children : hint;
  const content = (
    <>
      {action.href === undefined && action.isPending ? (
        <Spinner size="sm" color="current" />
      ) : (
        <span {...stylex.props(!failed && chipStyles.mark, vocab.firstLine)}>
          <Icon glyph={icon} size="sm" />
        </span>
      )}
      <span id={valueId} {...stylex.props(chipStyles.value)}>
        <span ref={valueRef} {...stylex.props(vocab.truncate)}>
          <bdi>{children}</bdi>
        </span>
        {detail && (
          <span {...stylex.props(chipStyles.detail, vocab.figures)}>
            {detail}
          </span>
        )}
      </span>
    </>
  );
  const face = [chipStyles.face, !!remove && chipStyles.beforeClose];
  const pressable = stylex.props(face, chipStyles.open);
  let trigger: ReactElement;
  if (action.href !== undefined) {
    trigger = (
      <a
        href={action.href}
        target="_blank"
        rel="noopener noreferrer"
        {...pressable}
      >
        {content}
      </a>
    );
  } else if (action.preview || action.onOpen) {
    const { onOpen, preview, ...button } = action;
    const props = {
      ...button,
      ...pressable,
      "aria-labelledby": valueId,
      children: content,
    };
    trigger = preview ? (
      <PreviewButton
        label={children}
        preview={preview}
        onOpen={onOpen}
        hint={hint}
        button={props}
      />
    ) : (
      <ButtonPrimitive
        {...props}
        onClick={(event) => onOpen?.(event.currentTarget)}
      />
    );
  } else {
    trigger = <span {...stylex.props(face)}>{content}</span>;
  }
  return (
    <Chip
      data-focus-inset=""
      variant="secondary"
      color={failed ? "danger" : "default"}
      {...stylex.props(chipStyles.chip, type.uiSm)}
    >
      {action.preview ? (
        trigger
      ) : (
        <Tooltip disabled={!tip}>
          {trigger}
          <Tooltip.Content>{tip}</Tooltip.Content>
        </Tooltip>
      )}
      {remove && (
        <Tooltip>
          <ButtonPrimitive
            {...stylex.props(chipStyles.closeBox, corner.pill)}
            onClick={remove.onClick}
            aria-labelledby={closeLabelId + " " + valueId}
          >
            <Icon glyph={X} size="xs" />
            <span id={closeLabelId} className="sr-only">
              {remove.label}
            </span>
          </ButtonPrimitive>
          <Tooltip.Content>{remove.label}</Tooltip.Content>
        </Tooltip>
      )}
    </Chip>
  );
}

function PreviewButton({
  label,
  preview,
  onOpen,
  hint,
  button,
}: {
  label: string;
  preview: Preview;
  onOpen?: (trigger: HTMLElement) => void;
  hint?: string;
  button: ButtonPrimitiveProps;
}) {
  const { text, origin, code, details } = preview;
  const [open, setOpen] = useState(false);
  const popup = useRef<HTMLDivElement>(null);
  return (
    <Popover openOnHover onPress={onOpen} open={open} onOpenChange={setOpen}>
      <ButtonPrimitive
        {...button}
        aria-description={hint}
        aria-keyshortcuts={onOpen ? "ArrowDown" : undefined}
        onKeyDown={(event) => {
          if (
            !onOpen ||
            event.key !== "ArrowDown" ||
            event.defaultPrevented ||
            event.altKey ||
            event.ctrlKey ||
            event.metaKey ||
            event.shiftKey ||
            isImeKey(event.nativeEvent)
          ) {
            return;
          }
          event.preventDefault();
          if (open) {
            popup.current?.focus();
          } else {
            setOpen(true);
          }
        }}
      />
      <Popover.Content
        ref={popup}
        tabIndex={-1}
        initialFocus={onOpen ? popup : undefined}
        placement="top start"
        aria-label={label}
        {...stylex.props(
          styles.card,
          code && styles.codeCard,
          !!details && styles.quoteCard,
        )}
      >
        {origin && (
          <div {...stylex.props(styles.origin, type.uiXs, vocab.truncate)}>
            <bdi>{origin}</bdi>
          </div>
        )}
        <ScrollRegion
          label={label}
          data-copyable=""
          data-focus-inset=""
          styles={[
            styles.text,
            !!details && [styles.quote, vocab.figures],
            code ? [styles.code, face.mono, type.code] : type.uiSm,
            !!origin && styles.underOrigin,
          ]}
        >
          {text}
        </ScrollRegion>
        {details && (
          <Disclosure summary={details.label} {...stylex.props(styles.details)}>
            <ScrollRegion
              label={details.label}
              data-copyable=""
              styles={[styles.notes, type.uiXs]}
            >
              {details.text}
            </ScrollRegion>
          </Disclosure>
        )}
      </Popover.Content>
    </Popover>
  );
}
