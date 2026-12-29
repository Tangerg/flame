import { Alert, Upload } from "@flame/icons/react";
import { createTranslator, importLabels } from "@flame/component-sdk";
import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, FileDrop, FileField, FormField, ImportField, useFileDrop } from "@flame/ui";
import { radius } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  target: { borderRadius: radius.field },
});

export function ImportFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [file, setFile] = useState(() =>
    variant === views.plain.id
      ? undefined
      : new File([new Uint8Array(variant === views.invalid.id ? 0 : 48_200)], copy.sampleFile),
  );
  return (
    <ImportField
      label={copy.file}
      labels={importLabels(createTranslator({}, locale))}
      locale={locale}
      accept=".xlsx"
      disabled={variant === views.disabled.id}
      hint="XLSX"
      error={file?.size === 0 && copy.fileRejected}
      value={file}
      onValueChange={(next) => {
        setFile(next);
        observe("valueChange", next?.name ?? null);
      }}
    />
  );
}

export function FileDropExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const refused = variant === views.disabled.id;
  const [preview, setPreview] = useState(variant !== views.plain.id);
  const [value, setValue] = useState<File>();
  const [error, setError] = useState<string>();
  function change(file: File | undefined) {
    setValue(file);
    setError(undefined);
    observe("valueChange", file?.name ?? null);
  }
  const cue = {
    refused,
    icon: refused ? Alert : Upload,
    label: refused ? copy.dropLocked : copy.boxDropping,
  };
  const target = useFileDrop({
    ...cue,
    onFiles(files) {
      setPreview(false);
      if (refused) {
        setError(copy.dropLocked);
      } else if (files.length !== 1) {
        setError(copy.oneFileOnly);
      } else {
        change(files[0]);
      }
    },
  });
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <FormField label={copy.dropTarget} error={error}>
        <FileDrop
          ref={target.ref}
          drop={preview ? cue : target.drop}
          {...stylex.props(styles.target)}
        >
          <FileField
            locale={locale}
            value={value}
            placeholder={copy.chooseFile}
            clearLabel={copy.removeFile}
            disabled={refused}
            onValueChange={change}
          />
        </FileDrop>
      </FormField>
      <div>
        <Button
          size="sm"
          variant="ghost"
          aria-pressed={preview}
          onClick={() => setPreview(!preview)}
        >
          {views.dropCue.title[locale]}
        </Button>
      </div>
    </div>
  );
}
