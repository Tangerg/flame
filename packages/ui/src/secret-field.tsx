import { Eye, EyeClosed } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useEffect, useRef, useState } from "react";
import { useContentVisible } from "./content-visibility";
import { Icon } from "./font-scale";
import { isImeKey } from "./keyboard";
import { useSharedRef } from "./shared-ref";
import { Input, type InputProps } from "./text-field";
import { color, space } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  root: {
    position: "relative",
    display: "flex",
    alignItems: "center",
    minWidth: 0,
  },
  action: {
    position: "absolute",
    insetInlineEnd: space.s1,
    "--button-fg": color.muted,
  },
  withAction: {
    paddingInlineEnd: "calc(var(--control-height-sm) + 2 * var(--spacing))",
  },
});

export interface SecretFieldProps extends Pick<
  InputProps,
  | "id"
  | "name"
  | "ref"
  | "aria-label"
  | "aria-invalid"
  | "aria-describedby"
  | "placeholder"
  | "autoFocus"
  | "disabled"
  | "variant"
  | "onChange"
> {
  value: string;
  showLabel: string;
  hideLabel: string;
}

export function SecretField({
  ref,
  value,
  showLabel,
  hideLabel,
  disabled,
  ...input
}: SecretFieldProps) {
  const field = useRef<HTMLInputElement>(null);
  const visible = useContentVisible();
  const [revealed, setRevealed] = useState(false);
  const available = !!value && !disabled && visible;
  if (!available && revealed) setRevealed(false);
  useEffect(() => {
    if (!revealed) return;
    const page = field.current!.ownerDocument;
    const hide = () => setRevealed(false);
    page.defaultView?.addEventListener("blur", hide);
    page.addEventListener("visibilitychange", hide);
    return () => {
      page.defaultView?.removeEventListener("blur", hide);
      page.removeEventListener("visibilitychange", hide);
    };
  }, [revealed]);

  return (
    <div
      data-slot="secret-field"
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          setRevealed(false);
        }
      }}
      onKeyDown={(event) => {
        if (
          revealed &&
          event.key === "Escape" &&
          !isImeKey(event.nativeEvent)
        ) {
          event.preventDefault();
          event.stopPropagation();
          setRevealed(false);
        }
      }}
      {...stylex.props(styles.root)}
    >
      <Input
        {...input}
        ref={useSharedRef(field, ref)}
        type={revealed ? "text" : "password"}
        value={value}
        disabled={disabled}
        fullWidth
        autoComplete="off"
        autoCorrect="off"
        autoCapitalize="none"
        spellCheck={false}
        onKeyDown={(event) => {
          if (event.key === "Enter" && isImeKey(event.nativeEvent)) {
            event.preventDefault();
          }
        }}
        {...stylex.props(vocab.mono, available && styles.withAction)}
      />
      {available && (
        <Tooltip.Button
          aria-label={revealed ? hideLabel : showLabel}
          variant="ghost"
          isIconOnly
          size="sm"
          type="button"
          onMouseDown={(event) => {
            if (event.button === 0) event.preventDefault();
          }}
          onClick={(event) => {
            const button = event.currentTarget;
            if (button.ownerDocument.activeElement !== button) {
              field.current?.focus({ preventScroll: true });
            }
            setRevealed(!revealed);
          }}
          {...stylex.props(styles.action)}
        >
          <Icon glyph={revealed ? EyeClosed : Eye} size="sm" />
        </Tooltip.Button>
      )}
    </div>
  );
}
