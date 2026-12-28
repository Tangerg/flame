import { useRef, useState } from "react";
import { Pencil, Trash } from "@flame/icons/react";
import { Button, MoreMenu, RecordExcerpt, TextEditorDialog, Toolbar } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function MoreMenuExample(props: LabExampleProps) {
  return <Note {...props} menu />;
}

export function TextEditorDialogExample(props: LabExampleProps) {
  return <Note {...props} />;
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
