import * as stylex from "@stylexjs/stylex";
import { ArrowUp, Stop } from "@flame/icons/react";
import { useCallback, useRef, type Ref } from "react";
import { handoffFocus } from "./focus";
import { Icon } from "./font-scale";
import { isImeKey } from "./keyboard";
import { useSharedRef } from "./shared-ref";
import {
  color,
  corner,
  leading,
  motion,
  radius,
  space,
  type,
} from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const forcedColors = "@media (forced-colors: active)";

const styles = stylex.create({
  surface: {
    "--message-edge": {
      default: "color-mix(in oklab, var(--foreground) 12%, transparent)",
      ":focus-within":
        "color-mix(in oklab, var(--foreground) 24%, transparent)",
    },
    display: "flex",
    alignItems: "flex-end",
    flexShrink: 0,
    padding: space.s1_5,
    borderRadius: radius.composer,
    backgroundColor: "var(--field-background)",
    boxShadow:
      "0 0 0 1px var(--message-edge), 0 2px 8px color-mix(in oklab, var(--shadow-cast, black) 12%, transparent)",
    cursor: "text",
    transitionProperty: "box-shadow",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
    outline: {
      default: null,
      [forcedColors]: {
        default: "1px solid CanvasText",
        ":focus-within": "var(--focus-ring)",
      },
    },
  },
  field: {
    "--message-block": `calc((max(var(--control-height-md), var(--control-target-min)) - 1lh) / 2)`,
    flex: 1,
    minWidth: 0,
    boxSizing: "border-box",
    fieldSizing: "content",
    minHeight: "calc(1lh + 2 * var(--message-block))",
    maxHeight: "calc(8lh + 2 * var(--message-block))",
    margin: 0,
    paddingBlock: "var(--message-block)",
    paddingInline: `${space.s2_5} ${space.s2}`,
    borderWidth: 0,
    outline: "none",
    resize: "none",
    overflowY: "auto",
    overscrollBehavior: "contain",
    color: color.foreground,
    backgroundColor: "transparent",
    fontFamily: "inherit",
    lineHeight: leading.body,
    "::placeholder": { color: "var(--field-placeholder, var(--muted))" },
  },
});

export interface MessageFieldProps {
  /** Names the field. */
  label: string;
  placeholder: string;
  value: string;
  onValueChange(value: string): void;
  sendLabel: string;
  onSend(): void;
  /** The message is on its way. */
  isPending?: boolean;
  /** No message can be sent now, though the next one can be written. */
  isHeld?: boolean;
  /** Takes the place of sending while the agent works. */
  stop?: {
    label: string;
    isPending: boolean;
    /** Something else is to be done first, such as answering a request. */
    isAside?: boolean;
    onStop(): void;
  };
  ref?: Ref<HTMLTextAreaElement>;
}

/** Where the next message is written. Enter sends it, Shift-Enter starts a line. */
export function MessageField({
  label,
  placeholder,
  value,
  onValueChange,
  sendLabel,
  onSend,
  isPending = false,
  isHeld = false,
  stop,
  ref,
}: MessageFieldProps) {
  const own = useRef<HTMLTextAreaElement>(null);
  const field = useSharedRef(own, ref);
  const isReady = !stop && !isHeld && !isPending && value.trim() !== "";
  // Its button changes with what can be done; the one with the focus leaves it to the field.
  const release = useCallback((slot: HTMLSpanElement | null) => {
    if (slot) return () => void handoffFocus(slot, own.current);
  }, []);
  return (
    <div
      data-slot="message-field"
      onMouseDown={(event) => {
        if (event.target !== event.currentTarget) return;
        event.preventDefault();
        own.current?.focus();
      }}
      {...stylex.props(styles.surface)}
    >
      <textarea
        ref={field}
        rows={1}
        dir="auto"
        aria-label={label}
        placeholder={placeholder}
        value={value}
        readOnly={isPending}
        onChange={(event) => onValueChange(event.target.value)}
        onKeyDown={(event) => {
          if (
            event.key !== "Enter" ||
            event.shiftKey ||
            isImeKey(event.nativeEvent)
          )
            return;
          event.preventDefault();
          if (isReady && !event.repeat) onSend();
        }}
        {...stylex.props(styles.field, type.uiMd)}
      />
      {/* A press that starts on Stop must not end on Send. */}
      <span key={stop ? "stop" : "send"} ref={release}>
        <Tooltip.Button
          aria-label={stop ? stop.label : sendLabel}
          variant={
            (stop ? !stop.isAside : isReady || isPending)
              ? "primary"
              : "tertiary"
          }
          isIconOnly
          disabled={!stop && !isReady}
          isPending={stop ? stop.isPending : isPending}
          onClick={stop ? stop.onStop : onSend}
          {...stylex.props(corner.pill)}
        >
          <Icon glyph={stop ? Stop : ArrowUp} />
        </Tooltip.Button>
      </span>
    </div>
  );
}
