import { useState } from "react";
import { ChoiceField, ChoiceList } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function ChoiceListExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const pending = variant === views.pending.id;
  const multiple = variant === views.multiple.id;
  const [value, setValue] = useState(multiple ? ["docx", "zip"] : ["docx"]);
  return (
    <ChoiceList
      aria-label={copy.formatLabel}
      multiple={multiple}
      numbered={variant === views.numbered.id}
      pending={pending}
      options={[
        {
          value: "docx",
          label: "DOCX",
          description: copy.formatEditable,
          note: !pending && !multiple ? copy.choiceSuggested : undefined,
        },
        {
          value: "pdf",
          label: "PDF",
          description: multiple || pending ? copy.formatPrint : copy.formatUnavailable,
          disabled: !multiple && !pending,
        },
        {
          value: "zip",
          label: "ZIP",
          description: copy.formatOriginals,
          note: pending ? copy.choiceApplying : undefined,
          busy: pending,
        },
      ]}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("selection", next.join(", "));
      }}
    />
  );
}

export function ChoiceFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const search = variant === views.searched.id;
  const multiple = search || variant === views.multiple.id;
  const validate = variant === views.invalid.id;
  const [value, setValue] = useState(validate ? [] : multiple ? ["PDF", "TXT"] : ["PDF"]);
  return (
    <ChoiceField
      label={copy.formatLabel}
      multiple={multiple}
      compact={!search && !validate}
      options={["DOCX", "PDF", "Markdown", "TXT", "HTML"].map((label) => ({ value: label, label }))}
      value={value}
      empty={copy.noFormat}
      error={validate && !value.length ? copy.formatRequired : undefined}
      search={
        search
          ? {
              label: copy.searchFormat,
              clearLabel: copy.clear,
              empty: copy.noFormat,
              hiddenSelection: (labels) =>
                copy.outsideFilter + " " + new Intl.ListFormat(locale).format(labels),
            }
          : undefined
      }
      onValueChange={(next) => {
        setValue(next);
        observe("selection", next.join(", "));
      }}
    />
  );
}
