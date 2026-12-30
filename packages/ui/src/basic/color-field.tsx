import { Input as BaseInput } from "@base-ui/react/input";
import * as stylex from "@stylexjs/stylex";
import {
  use,
  useId,
  useRef,
  useState,
  type ComponentPropsWithRef,
} from "react";
import { clsx } from "clsx";
import { ButtonPrimitive } from "./button-primitive";
import { fieldGroup, groupInput } from "./field-group.styles";
import { selectOnPress } from "../focus";
import { isImeKey } from "../keyboard";
import { useRetainedFocus } from "./retained-focus";
import { SurfaceContext } from "../surface-context";
import { corner, font, space } from "../tokens.stylex";

const styles = stylex.create({
  picker: {
    display: "flex",
    flexShrink: 0,
    alignSelf: "stretch",
    alignItems: "center",
    paddingInlineStart: space.s3,
    paddingInlineEnd: space.s2,
    cursor: "var(--cursor-interactive)",
    outlineOffset: -4,
  },
  swatch: {
    width: space.s4,
    height: space.s4,
    forcedColorAdjust: "none",
    boxShadow:
      "inset 0 0 0 1px color-mix(in srgb, var(--foreground) 18%, transparent)",
  },
  input: {
    "@layer components": {
      paddingInlineStart: 0,
      fontFamily: font.mono,
      textAutospace: "no-autospace",
    },
  },
});

export interface ColorFieldProps extends Omit<
  ComponentPropsWithRef<"input">,
  "children" | "defaultValue" | "onChange" | "type" | "value"
> {
  /** Always a whole color, as in "#0f1117". */
  value: string;
  onValueChange(value: string): void;
  /** Names the swatch, which opens the system's color picker. */
  pickLabel: string;
}

/** Reads "#0f1117", "0F1117" and "#fff". */
export function readColor(written: string) {
  const digits = written.normalize("NFKC").trim().replace(/^#/, "");
  if (!/^(?:[\da-f]{3}){1,2}$/i.test(digits)) return undefined;
  const pairs = digits.length === 3 ? digits.replace(/./g, "$&$&") : digits;
  return `#${pairs.toLowerCase()}`;
}

/**
 * A color, written as its hex value or picked. What is written counts once the
 * user confirms or leaves it, so a value that is only half there changes nothing.
 * `className` and `style` place the whole field; everything else is the input's.
 */
export function ColorField({
  className,
  disabled = false,
  onBlur,
  onKeyDown,
  onMouseDown,
  onValueChange,
  pickLabel,
  style,
  value,
  ...props
}: ColorFieldProps) {
  const [draft, setDraft] = useState<string>();
  const picker = useRef<HTMLInputElement>(null);
  const valueId = useId();
  const raised = use(SurfaceContext);

  function choose(color: string | undefined) {
    setDraft(undefined);
    if (color && color !== value.toLowerCase()) onValueChange(color);
  }

  const input = useRetainedFocus({
    ...props,
    disabled,
    onBlur(event) {
      if (draft !== undefined) choose(readColor(draft));
      onBlur?.(event as Parameters<NonNullable<typeof onBlur>>[0]);
    },
  });
  return (
    <BaseInput
      autoCapitalize="none"
      autoComplete="off"
      spellCheck={false}
      {...input}
      value={draft ?? value.toUpperCase()}
      onValueChange={setDraft}
      onMouseDown={(event) => {
        onMouseDown?.(event);
        selectOnPress(event);
      }}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        if (
          event.key !== "Enter" ||
          draft === undefined ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        // Its form would be sent with the color from before.
        event.preventDefault();
        choose(readColor(draft));
      }}
      render={(element, state) => (
        <div
          data-slot="color-field"
          style={style}
          className={clsx(
            stylex.props(
              fieldGroup({
                raised,
                invalid: state.valid === false,
                disabled: state.disabled || disabled,
              }),
            ).className,
            className,
          )}
        >
          <ButtonPrimitive
            aria-label={pickLabel}
            aria-describedby={valueId}
            disabled={state.disabled || disabled}
            onClick={() => picker.current?.click()}
            {...stylex.props(styles.picker, corner.pill)}
          >
            <span
              {...stylex.props(styles.swatch, corner.pill)}
              style={{ backgroundColor: value }}
            />
          </ButtonPrimitive>
          <span id={valueId} className="sr-only">
            {value.toUpperCase()}
          </span>
          <input
            ref={picker}
            type="color"
            hidden
            disabled={state.disabled || disabled}
            value={value}
            onChange={(event) => choose(event.currentTarget.value)}
          />
          <input {...element} {...stylex.props(groupInput, styles.input)} />
        </div>
      )}
    />
  );
}
