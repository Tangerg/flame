import { Alert, Upload } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode } from "react";
import { FileDrop } from "./file-drop";
import { FileField, type FileFieldProps } from "../basic/file-field";
import { FormField } from "./form";
import { Notice } from "../basic/notice";
import { SurfaceContext } from "../surface-context";
import { layout, radius } from "../tokens.stylex";
import { useFileDrop } from "./use-file-drop";

const styles = stylex.create({
  field: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.labelGap,
  },
  target: { borderRadius: radius.field },
});

export interface ImportFieldLabels {
  choose: string;
  remove: string;
  drop: string;
  unavailable: string;
  single: string;
  unsupported: string;
}

export interface ImportFieldProps extends Pick<
  FileFieldProps,
  "value" | "onValueChange" | "accept" | "disabled" | "locale"
> {
  label: string;
  labels: ImportFieldLabels;
  hint?: ReactNode;
  error?: ReactNode;
}

function offered(file: File, accept: string) {
  const name = file.name.toLowerCase();
  const type = file.type.toLowerCase();
  return accept
    .toLowerCase()
    .split(",")
    .some((part) => {
      const format = part.trim();
      if (format.startsWith(".")) return name.endsWith(format);
      if (format.endsWith("/*")) return type.startsWith(format.slice(0, -1));
      return format !== "" && format === type;
    });
}

export function ImportField({
  accept,
  label,
  labels,
  hint,
  error,
  disabled = false,
  locale,
  onValueChange,
  value,
}: ImportFieldProps) {
  const [refusal, setRefusal] = useState<"single" | "unsupported">();
  // A file picker may also hand over what it does not offer.
  function choose(file: File | undefined) {
    if (disabled) return;
    if (file && accept && !offered(file, accept)) {
      setRefusal("unsupported");
      return;
    }
    setRefusal(undefined);
    onValueChange(file);
  }
  const target = useFileDrop({
    label: disabled ? labels.unavailable : labels.drop,
    icon: disabled ? Alert : Upload,
    refused: disabled,
    onFiles(files) {
      if (disabled) return;
      const [file] = files;
      if (files.length > 1) {
        setRefusal("single");
      } else if (file) {
        choose(file);
      } else {
        setRefusal("unsupported");
      }
    },
  });
  return (
    <div data-slot="import-field" {...stylex.props(styles.field)}>
      <FormField label={label} hint={hint} error={error}>
        <FileDrop {...target} {...stylex.props(styles.target)}>
          <FileField
            accept={accept}
            clearLabel={labels.remove}
            disabled={disabled}
            locale={locale}
            placeholder={labels.choose}
            value={value}
            onValueChange={choose}
          />
        </FileDrop>
      </FormField>
      {refusal && (
        <SurfaceContext value>
          <Notice status="warning">{labels[refusal]}</Notice>
        </SurfaceContext>
      )}
    </div>
  );
}
