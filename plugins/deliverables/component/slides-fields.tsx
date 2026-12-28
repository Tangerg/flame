import { useEffect, useState } from "react";
import { type Translate } from "@flame/component-sdk";
import {
  isImeKey,
  FormField,
  FormRow,
  RecordGroup,
  TextArea,
  Input,
} from "@flame/ui";
import { frameSchema, type Frame } from "../contracts/content";
import { EMU_PER_INCH, inches } from "./slides-presentation";

function FrameField({
  field,
  value,
  editable,
  onCommit,
  t,
}: {
  field: keyof Frame;
  value: number;
  editable: boolean;
  onCommit(value: number): void;
  t: Translate;
}) {
  const [text, setText] = useState<string>();
  useEffect(() => setText(undefined), [value]);
  const extent = field === "width" || field === "height";
  const next =
    text === undefined || text === inches(value)
      ? value
      : Math.round(Number(text) * EMU_PER_INCH);
  const invalid =
    text === "" ||
    (extent && Number(text) < 0) ||
    !frameSchema.shape[field].safeParse(next).success;
  function commit() {
    if (text === undefined || !editable || invalid) return;
    setText(undefined);
    if (next !== value) onCommit(next);
  }
  return (
    <FormField
      label={t(`slides.frame.${field}`)}
      error={
        invalid
          ? t(extent ? "slides.frame.extent" : "slides.frame.invalid")
          : undefined
      }
    >
      <Input
        type="number"
        step="0.01"
        inputMode="decimal"
        value={text ?? inches(value)}
        onChange={(event) => setText(event.target.value)}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
          if (event.key === "Enter") {
            event.preventDefault();
            commit();
          } else if (event.key === "Escape" && text !== undefined) {
            event.preventDefault();
            setText(undefined);
          }
        }}
        readOnly={!editable}
      />
    </FormField>
  );
}

export function FrameFields({
  frame,
  editable,
  onCommit,
  t,
}: {
  frame: Frame;
  editable: boolean;
  onCommit(frame: Frame): void;
  t: Translate;
}) {
  const control = (field: keyof Frame) => (
    <FrameField
      field={field}
      value={frame[field]}
      editable={editable}
      onCommit={(value) => onCommit({ ...frame, [field]: value })}
      t={t}
    />
  );
  return (
    <RecordGroup>
      <FormRow compact>
        {control("x")}
        {control("y")}
      </FormRow>
      <FormRow compact>
        {control("width")}
        {control("height")}
      </FormRow>
    </RecordGroup>
  );
}

export function RunField({
  label: title,
  text,
  editable,
  onCommit,
}: {
  label: string;
  text: string;
  editable: boolean;
  onCommit(text: string): void;
}) {
  const [value, setValue] = useState(text);
  useEffect(() => setValue(text), [text]);
  return (
    <FormField label={title}>
      <TextArea
        rows={1}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        onKeyDown={(event) => {
          if (
            event.key === "Escape" &&
            value !== text &&
            !event.defaultPrevented &&
            !isImeKey(event.nativeEvent)
          ) {
            event.preventDefault();
            setValue(text);
          }
        }}
        onBlur={() => {
          if (value !== text) onCommit(value);
        }}
        readOnly={!editable}
      />
    </FormField>
  );
}
