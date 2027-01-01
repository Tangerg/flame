import { Eye, EyeClosed } from "@flame/icons/react";
import { useEffect, useRef, useState } from "react";
import { useContentVisible } from "../content-visibility";
import { Icon } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { useSharedRef } from "../shared-ref";
import { InputGroup } from "../basic/input-group";
import type { InputProps } from "../basic/text-field";
import { Tooltip } from "../basic/tooltip";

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
    >
      <InputGroup
        {...input}
        ref={useSharedRef(field, ref)}
        type={revealed ? "text" : "password"}
        value={value}
        disabled={disabled}
        literal
        action={
          available ? (
            <Tooltip.Button
              aria-label={revealed ? hideLabel : showLabel}
              variant="ghost"
              tone="muted"
              isIconOnly
              size="xs"
              type="button"
              onMouseDown={(event) => {
                if (event.button === 0) event.preventDefault();
              }}
              // Chrome would take the caret from the field the click replaced.
              onMouseUp={(event) => event.preventDefault()}
              onClick={(event) => {
                const button = event.currentTarget;
                if (button.ownerDocument.activeElement !== button) {
                  field.current?.focus({ preventScroll: true });
                }
                setRevealed(!revealed);
              }}
            >
              <Icon glyph={revealed ? EyeClosed : Eye} size="sm" />
            </Tooltip.Button>
          ) : undefined
        }
      />
    </div>
  );
}
