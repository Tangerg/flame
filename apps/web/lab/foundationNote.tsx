import { useRef, useState } from "react";
import { createTranslator } from "@flame/component-sdk";
import { Copy, Pencil, Trash } from "@flame/icons/react";
import {
  Button,
  ClipboardReceiptProvider,
  CodeField,
  CopyMenu,
  type CopyReceipt,
  Metadata,
  MoreMenu,
  RecordExcerpt,
  TextEditorDialog,
  Toolbar,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function CopyMenuExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const copied = createTranslator({}, locale)("common.copied");
  const [receipt, setReceipt] = useState<CopyReceipt>();
  const note = {
    label: copy.copyNote,
    material: () => copy.readerTitle + "\n\n" + copy.readerBody,
  };
  const title = { label: copy.copyTitle, material: copy.readerTitle };
  return (
    <ClipboardReceiptProvider
      onReceipt={(result) => {
        setReceipt(result);
        observe(result.status, result.label);
      }}
    >
      <Toolbar
        label={copy.readerTitle}
        actions={
          variant === views.row.id ? (
            <MoreMenu label={copy.more}>
              <CopyMenu.Item icon={Copy} {...note} />
              <CopyMenu.Item icon={Copy} {...title} />
            </MoreMenu>
          ) : (
            <CopyMenu
              label={copy.copy}
              copiedLabel={copied}
              items={variant === views.inline.id ? [note] : [note, title]}
            />
          )
        }
      >
        {copy.readerTitle}
      </Toolbar>
      <RecordExcerpt>{copy.readerBody}</RecordExcerpt>
      <Metadata role="status">
        {receipt && (
          <span key={receipt.id}>{receipt.status === "copied" ? copied : copy.copyFailed}</span>
        )}
      </Metadata>
    </ClipboardReceiptProvider>
  );
}

export function MoreMenuExample(props: LabExampleProps) {
  return <Note {...props} menu />;
}

export function TextEditorDialogExample(props: LabExampleProps) {
  return <Note {...props} />;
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
