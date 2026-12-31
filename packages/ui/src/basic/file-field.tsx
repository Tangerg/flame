import { Field as BaseField } from "@base-ui/react/field";
import { Upload } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { use, useId, useRef, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { ButtonPrimitive } from "./button-primitive";
import { formatBytes } from "../byte-size";
import { CloseButton } from "./close-button";
import { FileIcon } from "./file-icon";
import { Icon } from "./font-scale";
import type { ControlProps } from "./retained-focus";
import { selectClasses } from "./select.styles";
import { SurfaceContext } from "../surface-context";
import { color, layout, space, type } from "../tokens.stylex";

const styles = stylex.create({
  root: { position: "relative", minWidth: 0 },
  trigger: {
    width: "100%",
    paddingInlineEnd: space.s3,
  },
  clearable: {
    paddingInlineEnd: `calc(${layout.controlHeightXs} + 2 * ${space.s1})`,
  },
  glyph: { flexShrink: 0, color: color.muted },
  size: {
    flexShrink: 0,
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
  },
  clear: {
    position: "absolute",
    insetBlock: 0,
    insetInlineEnd: space.s1,
    marginBlock: "auto",
  },
});

export interface FileFieldProps extends Omit<
  ComponentPropsWithRef<"button">,
  "children" | "defaultValue" | "onChange" | "type" | "value"
> {
  value: File | undefined;
  /** Receives nothing once the user takes the file out. */
  onValueChange(file: File | undefined): void;
  /** The types offered, as in a file input's `accept`. */
  accept?: string;
  /** Invites a choice while the field holds no file. */
  placeholder: string;
  /** Names the button that takes the file out; without it a file is only replaced. */
  clearLabel?: string;
  locale: string;
}

/** One file from the user's disk. */
export function FileField({
  accept,
  className,
  clearLabel,
  disabled = false,
  locale,
  onClick,
  onValueChange,
  placeholder,
  style,
  value,
  ...props
}: FileFieldProps) {
  const raised = use(SurfaceContext);
  const root = useRef<HTMLDivElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const valueId = useId();
  const clearable = Boolean(value && clearLabel);
  const styled = stylex.props(styles.root);
  const trigger = stylex.props(styles.trigger, clearable && styles.clearable);
  return (
    <div
      ref={root}
      data-slot="file-field"
      style={style}
      className={clsx(styled.className, className)}
    >
      <BaseField.Control
        {...(props as ControlProps)}
        disabled={disabled}
        render={(control, state) => (
          <ButtonPrimitive
            {...control}
            disabled={state.disabled}
            aria-labelledby={[
              control["aria-labelledby"] ??
                (control["aria-label"] && control.id),
              valueId,
            ]
              .filter(Boolean)
              .join(" ")}
            onClick={(event) => {
              onClick?.(event);
              if (!event.defaultPrevented) picker.current?.click();
            }}
            className={clsx(
              selectClasses.trigger({
                raised,
                disabled: state.disabled,
                invalid: state.valid === false,
              }),
              trigger.className,
            )}
          >
            {value ? (
              <FileIcon path={value.name} />
            ) : (
              <Icon glyph={Upload} size="sm" {...stylex.props(styles.glyph)} />
            )}
            <span id={valueId} className={selectClasses.value(!value, "file")}>
              {value?.name ?? placeholder}
            </span>
            {value && (
              <span {...stylex.props(styles.size, type.uiXs)}>
                {formatBytes(locale, value.size)}
              </span>
            )}
          </ButtonPrimitive>
        )}
      />
      {clearLabel && clearable && (
        <CloseButton
          aria-label={clearLabel}
          disabled={disabled}
          onClick={() => {
            onValueChange(undefined);
            root.current?.querySelector("button")?.focus();
          }}
          {...stylex.props(styles.clear)}
        />
      )}
      <input
        ref={picker}
        type="file"
        hidden
        accept={accept}
        onChange={(event) => {
          const file = event.currentTarget.files?.[0];
          // The same file can be chosen again after it changed on disk.
          event.currentTarget.value = "";
          if (file) onValueChange(file);
        }}
      />
    </div>
  );
}
