import { Field as BaseField } from "@base-ui/react/field";
import { Upload } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { formatBytes } from "./byte-size";
import { CloseButton } from "./close-button";
import { FileIcon } from "./file-icon";
import { Icon } from "./font-scale";
import type { ControlProps } from "./retained-focus";
import { selectVariants, type SelectVariants } from "./select.styles";
import { useFieldVariant } from "./surface-context";
import { color, layout, type } from "./tokens.stylex";

const styles = stylex.create({
  root: { position: "relative", minWidth: 0 },
  trigger: {
    width: "100%",
    alignItems: "center",
    gap: layout.controlGap,
    paddingInlineEnd: "0.75rem",
  },
  clearable: { paddingInlineEnd: "2.125rem" },
  glyph: { flexShrink: 0, color: color.muted },
  size: {
    flexShrink: 0,
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
  },
  clear: {
    "--close-button-size": "1.25rem",
    position: "absolute",
    insetBlock: 0,
    insetInlineEnd: "0.375rem",
    marginBlock: "auto",
  },
});

export interface FileFieldProps
  extends
    Omit<
      ComponentPropsWithRef<"button">,
      "children" | "defaultValue" | "onChange" | "type" | "value"
    >,
    SelectVariants {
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
  variant,
  ...props
}: FileFieldProps) {
  const slots = selectVariants({ variant: useFieldVariant(variant) });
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
          // The command that takes the file also disables the field, and must
          // not cost the user the focus it would return to.
          <button
            {...control}
            type="button"
            disabled={undefined}
            aria-disabled={state.disabled || undefined}
            aria-labelledby={[
              control["aria-labelledby"] ??
                (control["aria-label"] && control.id),
              valueId,
            ]
              .filter(Boolean)
              .join(" ")}
            onClick={(event) => {
              onClick?.(event);
              if (!state.disabled) picker.current?.click();
            }}
            className={clsx(
              slots.trigger({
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
            <span id={valueId} className={slots.value(!value)}>
              {value?.name ?? placeholder}
            </span>
            {value && (
              <span {...stylex.props(styles.size, type.uiXs)}>
                {formatBytes(locale, value.size)}
              </span>
            )}
          </button>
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
