import { X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useState, type ReactElement } from "react";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { Disclosure } from "./disclosure";
import { Icon, type IconGlyph } from "./font-scale";
import { isImeKey } from "../keyboard";
import { toneInk } from "../tone-ink";
import { Popover } from "./popover";
import { popup } from "./popup.stylex";
import { ScrollRegion } from "./scroll-region";
import { Spinner } from "./spinner";
import {
  color,
  face,
  layout,
  leading,
  motion,
  radius,
  room,
  space,
  surface,
  type,
} from "../tokens.stylex";
import { useClampedText } from "./text-clipping";
import { Tooltip } from "./tooltip";
import { vocab } from "../vocabulary";

const PRESSABLE = ":has(> :is(a, button):first-child:hover)";
const PEEKED = ":has(> [data-popup-open])";

const chipStyles = stylex.create({
  chip: {
    [room.ghostFill]: surface.defaultHover,
    display: "inline-flex",
    flexShrink: 0,
    alignItems: "center",
    maxWidth: "100%",
    minHeight: layout.controlHeightSm,
    borderRadius: radius.button,
    backgroundColor: {
      default: surface.default,
      [PEEKED]: surface.defaultHover,
      "@media (hover: hover)": { [PRESSABLE]: surface.defaultHover },
    },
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
  close: { marginInlineEnd: space.s0_5 },
});

const styles = stylex.create({
  card: { width: "max-content", maxWidth: `min(24rem, ${popup.width})` },
  codeCard: { maxWidth: `min(36rem, ${popup.width})` },
  quoteCard: { width: "24rem" },
  quote: { paddingBlockEnd: space.s1, tabSize: "6em" },
  details: {
    flexShrink: 0,
    paddingInline: space.s4,
    paddingBlockEnd: space.s2,
  },
  notes: {
    maxHeight: `min(12rem, 0.42 * ${popup.height})`,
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
    minHeight: 0,
    maxHeight: "16rem",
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
  const valueRef = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(valueRef, children);
  const tip = clipped ? children : hint;
  const content = (
    <>
      {action.href === undefined && action.isPending ? (
        <Spinner size="sm" />
      ) : (
        <Icon
          glyph={icon}
          size="sm"
          {...stylex.props(!failed && chipStyles.mark)}
        />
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
    <span
      data-slot="attachment-chip"
      data-focus-inset=""
      {...stylex.props(chipStyles.chip, type.uiSm, failed && toneInk.danger)}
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
        <Tooltip.Button
          aria-label={`${remove.label} ${children}`}
          hint={remove.label}
          variant="ghost"
          tone="muted"
          size="xs"
          shape="pill"
          isIconOnly
          onClick={remove.onClick}
          {...stylex.props(chipStyles.close)}
        >
          <Icon glyph={X} size="xs" />
        </Tooltip.Button>
      )}
    </span>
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
  const card = useRef<HTMLDivElement>(null);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <Popover.Trigger openOnHover onPress={onOpen}>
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
              card.current?.focus();
            } else {
              setOpen(true);
            }
          }}
        />
      </Popover.Trigger>
      <Popover.Content
        ref={card}
        tabIndex={-1}
        initialFocus={onOpen ? card : undefined}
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
          {...stylex.props(
            styles.text,
            !!details && [styles.quote, vocab.figures],
            code ? [styles.code, face.mono, type.code] : type.uiSm,
            !!origin && styles.underOrigin,
          )}
        >
          {text}
        </ScrollRegion>
        {details && (
          <Disclosure summary={details.label} {...stylex.props(styles.details)}>
            <ScrollRegion
              label={details.label}
              data-copyable=""
              {...stylex.props(styles.notes, type.uiXs)}
            >
              {details.text}
            </ScrollRegion>
          </Disclosure>
        )}
      </Popover.Content>
    </Popover>
  );
}
