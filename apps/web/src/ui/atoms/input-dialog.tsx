import { useId, useLayoutEffect, useRef, type ComponentProps, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, FormField, ModalDialog, TextField, SystemMessage, vocab } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
interface InputDialogProps {
  title: ReactNode;
  description?: ReactNode;
  label: string;
  value: string;
  busy: boolean;
  dismissible?: boolean;
  finalFocus?: ComponentProps<typeof ModalDialog>["finalFocus"];
  error?: string | null;
  fieldError?: string;
  confirmLabel: string;
  cancelLabel: string;
  onChange?(value: string): void;
  onConfirm(): void;
  onClose(): void;
  browse?: { label: string; run(): void };
}

export function InputDialog(props: InputDialogProps) {
  const field = useRef<HTMLInputElement>(null);
  const errorRef = useRef<HTMLElement>(null);
  const errorId = useId();
  const setErrorElement = (element: HTMLElement | null) => {
    errorRef.current = element;
  };
  useLayoutEffect(() => {
    if (props.fieldError) field.current?.focus({ preventScroll: true });
    if (props.error || props.fieldError) errorRef.current?.scrollIntoView({ block: "nearest" });
  }, [props.error, props.fieldError]);
  return (
    <ModalDialog
      open
      title={props.title}
      description={props.description}
      dismissible={props.dismissible}
      initialFocus={field}
      finalFocus={props.finalFocus}
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
      onSubmit={(event) => {
        event.preventDefault();
        if (!props.busy && props.value.trim()) props.onConfirm();
      }}
      auxiliaryAction={
        props.browse && (
          <Button type="button" variant="ghost" disabled={props.busy} onClick={props.browse.run}>
            {props.browse.label}
          </Button>
        )
      }
      footer={
        <>
          <Button
            type="button"
            variant="ghost"
            disabled={props.dismissible === false}
            onClick={props.onClose}
          >
            {props.cancelLabel}
          </Button>
          <Button
            type="submit"
            variant="primary"
            disabled={!props.value.trim()}
            pending={props.busy}
          >
            {props.confirmLabel}
          </Button>
        </>
      }
    >
      <FormField label={props.label}>
        <TextField
          ref={field}
          font="mono"
          size="lg"
          aria-label={props.label}
          aria-describedby={props.fieldError || props.error ? errorId : undefined}
          invalid={Boolean(props.fieldError)}
          value={props.value}
          pending={props.busy}
          readOnly={!props.onChange}
          onChange={(event) => props.onChange?.(event.target.value)}
          autoComplete="off"
        />
        {props.fieldError && (
          <span
            ref={setErrorElement}
            id={errorId}
            role="alert"
            {...stylex.props(vocab.negative, typeStep.uiSm)}
          >
            {props.fieldError}
          </span>
        )}
      </FormField>
      {props.error && !props.fieldError && (
        <SystemMessage ref={setErrorElement} id={errorId} variant="error">
          {props.error}
        </SystemMessage>
      )}
    </ModalDialog>
  );
}
