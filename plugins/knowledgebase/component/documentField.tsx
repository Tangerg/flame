import { useState, type ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { Button, FormField, Input, TextArea } from "@flame/ui";
import { parseDocument, type DocumentReference } from "./documentReference";

/** Takes the reference of a document of Deliverables, and says which one it is. */
export function DocumentField({
  value,
  onValueChange,
  hint,
  error,
  readOnly,
  t,
}: {
  value: DocumentReference | undefined;
  onValueChange(value: DocumentReference | undefined): void;
  /** About the document that is chosen. */
  hint?: ReactNode;
  error?: ReactNode;
  readOnly?: boolean;
  t: Translate;
}) {
  const [text, setText] = useState("");
  // What takes the place of the field that was used takes its focus.
  const [isUsed, setUsed] = useState(false);
  function change(text: string) {
    setText(text);
    setUsed(true);
    onValueChange(parseDocument(text));
  }
  return value ? (
    <FormField
      label={t("document")}
      hint={hint}
      error={error}
      action={
        <Button
          variant="tertiary"
          disabled={readOnly}
          onClick={() => change("")}
        >
          {t("document.change")}
        </Button>
      }
    >
      <Input readOnly autoFocus={isUsed} value={value.title} />
    </FormField>
  ) : (
    <FormField
      label={t("document")}
      hint={t("document.hint")}
      error={text.trim() ? t("document.invalid") : error}
    >
      <TextArea
        rows={2}
        autoFocus={isUsed}
        spellCheck={false}
        value={text}
        readOnly={readOnly}
        onChange={({ target }) => change(target.value)}
      />
    </FormField>
  );
}
