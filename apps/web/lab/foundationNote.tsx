import { useRef, useState } from "react";
import { createTranslator } from "@flame/component-sdk";
import { Pencil, Trash } from "@flame/icons/react";
import {
  Button,
  CodeField,
  LimitedTextField,
  LiteralField,
  MoreMenu,
  RecordExcerpt,
  TextEditorDialog,
  Toolbar,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function MoreMenuExample(props: LabExampleProps) {
  return <Note {...props} menu />;
}

export function TextEditorDialogExample(props: LabExampleProps) {
  return <Note {...props} />;
}

export function LimitedTextFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const note = variant === views.multiline.id;
  const invalid = variant === views.invalid.id;
  const [text, setText] = useState(invalid ? "" : note ? copy.readerBody : copy.readerTitle);
  const field = {
    limitLabel: t("common.textLimit"),
    value: text,
    onValueChange(next: string) {
      setText(next);
      observe("length", next.length);
    },
  };
  return note ? (
    <LimitedTextField
      {...field}
      label={copy.note}
      rows={3}
      maxLength={128}
      placeholder={copy.notePlaceholder}
    />
  ) : (
    <LimitedTextField
      {...field}
      label={copy.name}
      hint={copy.nameHint}
      error={invalid && !text.trim() && copy.invalid}
      maxLength={16}
    />
  );
}

export function LiteralFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const address = variant === views.invalid.id;
  const folder = variant === views.withActions.id;
  const initial = address
    ? "https://example.com/east bank"
    : folder
      ? "/work/东岸/Notes"
      : "review/Ferry-Q3";
  const [value, setValue] = useState(initial);
  function change(next: string) {
    setValue(next);
    observe("value", next);
  }
  return (
    <LiteralField
      label={address ? copy.address : folder ? copy.folder : copy.contextBranch}
      inputMode={address ? "url" : undefined}
      hint={address && copy.addressHint}
      error={address && /\s/u.test(value) && copy.addressError}
      action={
        folder && (
          <Button variant="tertiary" onClick={() => change(initial)}>
            {copy.reset}
          </Button>
        )
      }
      readOnly={variant === views.readOnly.id}
      value={value}
      onValueChange={change}
    />
  );
}

export function CodeFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const compact = variant === views.short.id;
  const readOnly = variant === views.readOnly.id;
  const invalid = variant === views.invalid.id;
  const [value, setValue] = useState(
    invalid ? '{"columns": 3,}' : JSON.stringify({ columns: 3, gap: 12 }, null, compact ? 0 : 2),
  );
  const [valid, setValid] = useState<boolean | undefined>(invalid ? false : undefined);
  function check() {
    try {
      JSON.parse(value);
    } catch (cause) {
      if (!(cause instanceof SyntaxError)) throw cause;
      setValid(false);
      observe("valid", false);
      return;
    }
    setValid(true);
    observe("valid", true);
  }
  return (
    <CodeField
      label="JSON"
      readOnly={readOnly}
      rows={compact ? "fit" : 5}
      action={
        !readOnly && (
          <Button variant="ghost" size="sm" onClick={check}>
            {copy.checkSyntax}
          </Button>
        )
      }
      value={value}
      hint={valid && <span role="status">{copy.validJSON}</span>}
      error={valid === false && copy.invalidJSON}
      onSubmit={readOnly ? undefined : check}
      onValueChange={(next) => {
        setValid(undefined);
        setValue(next);
      }}
    />
  );
}

function Note({ locale, variant, observe, menu }: LabExampleProps & { menu?: boolean }) {
  const copy = foundationMessages[locale];
  const literal = variant === views.snippet.id;
  const name = literal ? copy.editSource : copy.editNote;
  const opener = useRef<HTMLButtonElement>(null);
  const [text, setText] = useState(
    literal
      ? "const distance = end - start;\nreturn distance / time;"
      : variant === views.invalid.id
        ? ""
        : copy.readerBody,
  );
  const [draft, setDraft] = useState("");
  const [open, setOpen] = useState(false);
  function edit() {
    setDraft(text);
    setOpen(true);
    observe("edit");
  }
  function save(next: string) {
    setText(next);
    setOpen(false);
    observe("save", next.length);
  }
  return (
    <>
      <Toolbar
        label={name}
        actions={
          menu ? (
            <MoreMenu
              ref={opener}
              label={copy.more}
              disabled={variant === views.disabled.id}
              isPending={variant === views.pending.id}
            >
              <MoreMenu.Item icon={Pencil} label={name} onAfterClose={edit} />
              <MoreMenu.Item
                icon={Trash}
                label={copy.clearNote}
                disabled={!text}
                onClick={() => save("")}
              />
            </MoreMenu>
          ) : (
            <Button variant="tertiary" size="sm" ref={opener} onClick={edit} aria-haspopup="dialog">
              {name}
            </Button>
          )
        }
      >
        {literal ? "distance.ts" : copy.readerTitle}
      </Toolbar>
      <RecordExcerpt>{text || copy.emptyNote}</RecordExcerpt>
      <TextEditorDialog
        open={open}
        title={name}
        value={draft}
        font={literal ? "mono" : "sans"}
        error={!literal && !draft.trim() ? copy.noteRequired : undefined}
        disabled={!literal && !draft.trim()}
        onValueChange={setDraft}
        cancelLabel={copy.cancel}
        submitLabel={copy.save}
        finalFocus={opener}
        onClose={() => {
          setOpen(false);
          observe("cancel");
        }}
        onSubmit={() => save(draft)}
      />
    </>
  );
}
