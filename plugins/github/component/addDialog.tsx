import { useState } from "react";
import {
  CommandStatus,
  type Remedy,
  type Translate,
} from "@flame/component-sdk";
import {
  FormDialog,
  FormField,
  Input,
  Notice,
  type FormDialogProps,
} from "@flame/ui";
import { METHODS } from "./methods";
import type { Operations } from "./operations";
import { parseReference, type Reference } from "./references";
import { refusalCode, refusalText } from "./refusals";
import { MAX_LINKS, type LinksState } from "./useLinks";

/** Takes a pull request into the project once GitHub knows it. */
export function AddDialog({
  operations,
  links,
  remedy,
  finalFocus,
  onAdded,
  onClose,
  t,
}: {
  operations: Operations;
  links: LinksState;
  remedy: Remedy;
  finalFocus: FormDialogProps["finalFocus"];
  onAdded(reference: Reference): void;
  onClose(): void;
  t: Translate;
}) {
  const [text, setText] = useState("");
  const [refusal, setRefusal] = useState<string>();
  const [unread, setUnread] = useState<unknown>();
  const [reading, setReading] = useState(false);
  const { command } = links;

  function submit() {
    const reference = parseReference(text.trim());
    if (!reference) return setRefusal(t("add.unreadable"));
    if (links.has(reference)) return onAdded(reference);
    if (links.links.length >= MAX_LINKS) {
      return setRefusal(t("add.full", { count: MAX_LINKS }));
    }
    const { repository, number } = reference;
    setUnread(undefined);
    setReading(true);
    operations
      .query(METHODS.pull, { repository, number })
      .then(() => void links.add(reference, () => onAdded(reference)))
      .catch((error: unknown) => {
        if (refusalCode(error) === "not_found") {
          setRefusal(refusalText(error, t));
        } else {
          setUnread(error);
        }
      })
      .finally(() => setReading(false));
  }

  return (
    <FormDialog
      open
      title={t("add")}
      feedback={
        unread === undefined ? (
          <CommandStatus command={command} explain={refusalText} t={t} />
        ) : (
          <Notice status="danger" action={remedy(unread)}>
            {refusalText(unread, t)}
          </Notice>
        )
      }
      submitLabel={t("add.confirm")}
      cancelLabel={t("common.cancel")}
      isPending={reading || command.running}
      disabled={command.busy}
      finalFocus={finalFocus}
      onSubmit={submit}
      onClose={onClose}
    >
      <FormField label={t("add.field")} hint={t("add.hint")} error={refusal}>
        <Input
          value={text}
          placeholder="owner/repo#42"
          onChange={({ target }) => {
            setText(target.value);
            setRefusal(undefined);
          }}
        />
      </FormField>
    </FormDialog>
  );
}
