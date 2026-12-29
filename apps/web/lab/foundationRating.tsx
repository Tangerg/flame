import { ThumbsDown, ThumbsUp } from "@flame/icons/react";
import { DialogPresence, FormDialog, RatingBar, RatingEditor } from "@flame/ui";
import { useRef, useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

interface SampleRating {
  rating?: "up" | "down";
  text: string;
}

function options(locale: LabExampleProps["locale"]) {
  const copy = foundationMessages[locale];
  return [
    { value: "up", label: copy.helpful, icon: ThumbsUp },
    { value: "down", label: copy.unhelpful, icon: ThumbsDown },
  ] as const;
}

function SampleEditor({
  locale,
  value,
  onChange,
  readOnly,
  pending,
  autoFocus,
}: Pick<LabExampleProps, "locale"> & {
  value: SampleRating;
  onChange(next: SampleRating): void;
  autoFocus?: boolean;
  readOnly?: boolean;
  pending?: boolean;
}) {
  const copy = foundationMessages[locale];
  return (
    <RatingEditor
      label={copy.ratingLabel}
      options={options(locale)}
      value={value.rating}
      onValueChange={(rating) => onChange({ ...value, rating })}
      commentLabel={copy.commentLabel}
      comment={value.text}
      onCommentChange={(text) => onChange({ ...value, text })}
      readOnly={readOnly}
      autoFocus={autoFocus}
      isPending={pending}
    />
  );
}

export function RatingBarExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [saved, setSaved] = useState<SampleRating>(
    variant === views.stored.id ? { rating: "up", text: copy.commentExample } : { text: "" },
  );
  const [draft, setDraft] = useState<SampleRating>();
  const opener = useRef<HTMLButtonElement>(null);
  const [warning, setWarning] = useState(variant === views.warning.id);
  return (
    <>
      <RatingBar
        label={copy.ratingLabel}
        options={options(locale)}
        value={saved.rating}
        pendingValue={variant === views.pending.id ? "up" : undefined}
        readOnly={warning}
        description={warning ? copy.ratingWarning : undefined}
        onRate={(rating) => {
          setSaved({ ...saved, rating });
          observe("rate", rating);
        }}
        comment={{
          ref: opener,
          label: warning ? copy.ratingWarning : saved.text ? copy.changeComment : copy.addComment,
          state: warning ? "warning" : saved.text ? undefined : "empty",
          onOpen: () => setDraft(saved),
        }}
      />
      <DialogPresence>
        {draft && (
          <FormDialog
            open
            title={copy.ratingTitle}
            cancelLabel={copy.cancel}
            submitLabel={copy.commentSave}
            disabled={!draft.rating && !draft.text.trim()}
            onClose={() => setDraft(undefined)}
            finalFocus={opener}
            onSubmit={() => {
              setSaved(draft);
              setWarning(false);
              setDraft(undefined);
              observe("save", draft.text);
            }}
          >
            <SampleEditor locale={locale} value={draft} onChange={setDraft} autoFocus />
          </FormDialog>
        )}
      </DialogPresence>
    </>
  );
}

export function RatingEditorExample({ locale, variant, observe }: LabExampleProps) {
  const [draft, setDraft] = useState<SampleRating>(
    variant === views.editable.id
      ? { text: "" }
      : { rating: "up", text: foundationMessages[locale].commentExample },
  );
  return (
    <SampleEditor
      locale={locale}
      value={draft}
      readOnly={variant === views.readOnly.id}
      pending={variant === views.pending.id}
      onChange={(next) => {
        setDraft(next);
        observe("change", next.rating ?? next.text);
      }}
    />
  );
}
