import { useRef, useState } from "react";
import { createTranslator } from "@flame/component-sdk";
import { EditList, type EditItem, InlineDiff, ReaderDialog, TextDiff } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

function passage({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  if (variant === views.snippet.id) {
    return {
      language: "ts",
      original: "export const seats = 32;\n",
      revised: "export const seats = 40;\n",
    };
  }
  if (variant === views.replacement.id) {
    return { original: copy.editOldRoom, revised: copy.editNewRoom };
  }
  return {
    original: copy.originalSentence,
    revised: variant === views.unchanged.id ? copy.originalSentence : copy.revisedSentence,
  };
}

export function InlineDiffExample(props: LabExampleProps) {
  return <InlineDiff {...passage(props)} locale={props.locale} />;
}

export function TextDiffExample(props: LabExampleProps) {
  const { locale, variant } = props;
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  return (
    <TextDiff
      {...passage(props)}
      locale={locale}
      label={variant === views.snippet.id ? "room.ts" : copy.editHours}
      labels={{
        changes: copy.editChange,
        original: copy.editOriginal,
        revised: copy.editRevised,
        copyOriginal: copy.editCopyOriginal,
        copyRevised: copy.editCopyRevised,
        copied: t("common.copied"),
        unchanged: copy.editSame,
        tooLarge: copy.editLarge,
      }}
    />
  );
}

export function EditListExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [selected, setSelected] = useState(["hours", "seats"]);
  const [opened, setOpened] = useState<EditItem>();
  const origin = useRef<HTMLButtonElement>(null);
  const choices = variant === views.multiple.id || variant === views.pending.id;
  const items: EditItem[] = [
    {
      key: "hours",
      title: copy.editHours,
      lines: [
        { label: copy.editDay, original: copy.editSat, revised: copy.editSun },
        { label: copy.time, original: "09:00", revised: "10:00" },
      ],
    },
    { key: "seats", title: copy.editCapacity, lines: [{ original: "32", revised: "40" }] },
    { key: "desk", title: copy.editCounter, status: copy.editRemoved, lines: [] },
    {
      key: "room",
      title: copy.editFloor,
      lines: [{ original: copy.editOldRoom, revised: copy.editNewRoom }],
    },
    {
      key: "visitors",
      title: copy.editNotice,
      lines: [{ original: copy.originalSentence, revised: copy.revisedSentence }],
    },
  ];
  const labels = {
    label: copy.editName,
    locale,
    describe: (original: string, revised: string) =>
      copy.editDescription.replace("{original}", original).replace("{revised}", revised),
  };
  if (choices) {
    return (
      <EditList
        {...labels}
        items={items}
        selection={{
          pending: variant === views.pending.id,
          value: selected,
          onValueChange(next) {
            setSelected(next);
            observe("selection", next.join(", "));
          },
        }}
      />
    );
  }
  return (
    <>
      <EditList
        {...labels}
        items={items.map((item) => ({ ...item, target: item.lines.length ? item : undefined }))}
        page={
          variant === views.incremental.id
            ? { size: 2, label: (count) => copy.editMore.replace("{count}", String(count)) }
            : undefined
        }
        onOpen={(item, button) => {
          origin.current = button;
          setOpened(item);
          observe("open", item.key);
        }}
      />
      <ReaderDialog
        open={!!opened}
        title={opened?.title ?? copy.editName}
        closeLabel={copy.close}
        finalFocus={origin}
        onClose={() => setOpened(undefined)}
      >
        {opened?.lines
          .map((line) => [line.label, line.revised].filter(Boolean).join(" "))
          .join("\n")}
      </ReaderDialog>
    </>
  );
}
