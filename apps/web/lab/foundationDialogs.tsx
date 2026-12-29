import * as stylex from "@stylexjs/stylex";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import {
  Button,
  ConfirmButton,
  ConfirmDialog,
  ContentDialog,
  DialogPresence,
  FormDialog,
  FormField,
  Input,
  LightboxDialog,
  Notice,
  RecordBody,
  TextArea,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { PlotExample } from "./foundationPlots";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function ContentDialogExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState(copy.pierNote);
  const opener = useRef<HTMLButtonElement>(null);
  function change(next: boolean) {
    setOpen(next);
    observe("openChange", next);
  }
  const content = (
    <div {...stylex.props(styles.stack)}>
      <FormField label={copy.name}>
        <Input readOnly value={copy.bankPier} />
      </FormField>
      <FormField label={copy.note}>
        <TextArea
          rows={3}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
            observe("note.length", event.target.value.length);
          }}
        />
      </FormField>
    </div>
  );
  return variant === views.trigger.id ? (
    <ContentDialog
      title={copy.readerTitle}
      closeLabel={copy.close}
      isDismissable
      trigger={<Button variant="outline">{copy.readerTitle}</Button>}
    >
      {content}
    </ContentDialog>
  ) : (
    <>
      <Button variant="outline" aria-haspopup="dialog" ref={opener} onClick={() => change(true)}>
        {copy.readerTitle}
      </Button>
      <DialogPresence>
        {open && (
          <ContentDialog
            open
            title={copy.readerTitle}
            closeLabel={copy.close}
            onClose={() => change(false)}
            finalFocus={opener}
            size="sm"
          >
            {content}
          </ContentDialog>
        )}
      </DialogPresence>
    </>
  );
}

function useDelayedAnswer(answer: () => void) {
  const [pending, setPending] = useState(false);
  const finish = useEffectEvent(answer);
  useEffect(() => {
    if (!pending) return;
    const timer = window.setTimeout(() => {
      setPending(false);
      finish();
    }, 800);
    return () => window.clearTimeout(timer);
  }, [pending]);
  return { pending, start: () => setPending(true) };
}

export function FormDialogExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [saved, setSaved] = useState({
    name: copy.bankPier,
    note: variant === views.invalid.id ? "" : copy.pierNote,
  });
  const [draft, setDraft] = useState<typeof saved>();
  const [attempted, setAttempted] = useState(false);
  const { pending, start } = useDelayedAnswer(() => {
    if (!draft) return;
    setAttempted(true);
    if (!draft.name.trim() || !draft.note.trim()) {
      observe("refused");
      return;
    }
    setSaved(draft);
    setDraft(undefined);
    observe("saved");
  });
  return (
    <>
      <Button
        aria-haspopup="dialog"
        variant="outline"
        onClick={() => {
          setAttempted(false);
          setDraft(saved);
          observe("open");
        }}
      >
        {copy.editNote}
      </Button>
      <DialogPresence>
        {draft && (
          <FormDialog
            open
            size={variant === views.sm.id || variant === views.lg.id ? variant : "md"}
            title={copy.editNote}
            submitLabel={copy.save}
            cancelLabel={copy.cancel}
            onSubmit={start}
            isPending={pending}
            onClose={() => {
              setDraft(undefined);
              observe("cancel");
            }}
          >
            <FormField label={copy.name} error={attempted && !draft.name.trim() && copy.invalid}>
              <Input
                value={draft.name}
                disabled={pending}
                onChange={(event) => setDraft({ ...draft, name: event.target.value })}
              />
            </FormField>
            <FormField
              label={copy.note}
              error={attempted && !draft.note.trim() && copy.noteRequired}
            >
              <TextArea
                rows={3}
                value={draft.note}
                disabled={pending}
                onChange={(event) => setDraft({ ...draft, note: event.target.value })}
              />
            </FormField>
          </FormDialog>
        )}
      </DialogPresence>
    </>
  );
}

export function ConfirmButtonExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const pending = variant === views.pending.id;
  const [draft, setDraft] = useState(copy.pierNote);
  return (
    <div {...stylex.props(styles.stack)}>
      <FormField label={copy.readerTitle}>
        <TextArea
          value={draft}
          rows={3}
          readOnly={pending}
          onChange={(event) => setDraft(event.currentTarget.value)}
        />
      </FormField>
      <div {...stylex.props(styles.pair)}>
        <ConfirmButton
          label={copy.discard}
          title={copy.confirmTitle}
          description={copy.discardNote}
          cancelLabel={copy.cancel}
          target={draft}
          invalidated={copy.discardChanged}
          disabled={!draft}
          isPending={pending}
          focusableWhenDisabled
          onConfirm={() => {
            setDraft("");
            observe("discard");
          }}
        />
      </div>
    </div>
  );
}

export function ConfirmDialogExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [state, setState] = useState<"idle" | "open" | "retry" | "invalidated" | "discarded">(
    "idle",
  );
  const { pending, start } = useDelayedAnswer(() => {
    const answer =
      variant === views.invalidated.id
        ? "invalidated"
        : variant === views.retry.id && state === "open"
          ? "retry"
          : "discarded";
    setState(answer);
    observe("answer", answer);
  });
  return (
    <div {...stylex.props(styles.pair)}>
      <Button
        variant="outline"
        aria-haspopup="dialog"
        onClick={() => {
          setState("open");
          observe("open");
        }}
      >
        {copy.discard}
      </Button>
      {state === "discarded" && <span role="status">{copy.discarded}</span>}
      <DialogPresence>
        {state !== "idle" && state !== "discarded" && (
          <ConfirmDialog
            open
            title={copy.confirmTitle}
            description={copy.discardNote}
            confirmLabel={copy.discard}
            cancelLabel={copy.cancel}
            destructive
            isPending={pending}
            invalidated={state === "invalidated" && copy.discardChanged}
            feedback={state === "retry" && <Notice status="danger">{copy.discardFailed}</Notice>}
            onConfirm={start}
            onCancel={() => {
              setState("idle");
              observe("cancel");
            }}
          />
        )}
      </DialogPresence>
    </div>
  );
}

const figure = stylex.create({
  chart: { width: `min(34rem, calc(95vw - 2 * ${space.s6}))` },
  close: { display: "flex", justifyContent: "end", marginBlockStart: space.s2 },
});

export function LightboxDialogExample(props: LabExampleProps) {
  const copy = foundationMessages[props.locale];
  const [open, setOpen] = useState(false);
  const reading = props.variant === views.document.id;
  const title = reading ? copy.readerTitle : copy.ferryStops;
  const dialog = {
    title,
    trigger: <Button variant="outline">{title}</Button>,
    open,
    onOpenChange(next: boolean) {
      setOpen(next);
      props.observe("openChange", next);
    },
  };
  if (reading) {
    return (
      <LightboxDialog {...dialog} kind="document" contentLabel={title} closeLabel={copy.close}>
        <RecordBody>{copy.readerJournal}</RecordBody>
      </LightboxDialog>
    );
  }
  return (
    <LightboxDialog {...dialog}>
      <div {...stylex.props(figure.chart)}>
        <PlotExample {...props} />
        <div {...stylex.props(figure.close)}>
          <Button variant="tertiary" onClick={() => dialog.onOpenChange(false)}>
            {copy.close}
          </Button>
        </div>
      </div>
    </LightboxDialog>
  );
}
