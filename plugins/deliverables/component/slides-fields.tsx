import type { Translate } from "@flame/component-sdk";
import { CommitField, FormRow, RecordGroup } from "@flame/ui";
import { frameSchema, type Frame } from "../contracts/content";
import { EMU_PER_INCH, inches } from "./slides-presentation";

const emu = (text: string) => Math.round(Number(text) * EMU_PER_INCH);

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
  const control = (field: keyof Frame) => {
    const extent = field === "width" || field === "height";
    return (
      <CommitField
        label={t(`slides.frame.${field}`)}
        type="number"
        step={0.01}
        value={inches(frame[field])}
        readOnly={!editable}
        validate={(text) => {
          if (
            text === "" ||
            (extent && Number(text) < 0) ||
            !frameSchema.shape[field].safeParse(emu(text)).success
          ) {
            return t(extent ? "slides.frame.extent" : "slides.frame.invalid");
          }
        }}
        onCommit={(text) => {
          const next = emu(text);
          if (next !== frame[field]) onCommit({ ...frame, [field]: next });
        }}
      />
    );
  };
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
