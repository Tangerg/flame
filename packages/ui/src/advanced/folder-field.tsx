import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { pathText } from "../basic/file-path";
import { FormField } from "./form";
import { SuggestField, type SuggestFieldProps } from "../basic/suggest-field";
import { color, weight } from "../tokens.stylex";
import { vocab } from "../vocabulary";
import { workspaceLabels } from "../workspace-labels";

const styles = stylex.create({
  path: { overflowWrap: "anywhere", whiteSpace: "pre-wrap" },
  prefix: { color: color.muted },
  name: { fontWeight: weight.medium },
});

export interface FolderFieldProps extends Pick<
  SuggestFieldProps,
  "value" | "onValueChange" | "ref" | "placeholder" | "disabled"
> {
  label: string;
  paths: readonly string[] | undefined;
  error?: ReactNode;
}

export function FolderField({
  label,
  error,
  paths = [],
  ...input
}: FolderFieldProps) {
  const labels = workspaceLabels(paths.filter(Boolean));
  return (
    <FormField label={label} error={error}>
      <SuggestField
        {...input}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        dir="ltr"
        suggestions={Array.from(labels, ([value, suffix]) => {
          const path = value.startsWith("/")
            ? value
            : value.replaceAll("\\", "/");
          const trimmed = path.replace(/\/+$/, "");
          const cut = trimmed.endsWith(suffix)
            ? trimmed.length - suffix.length
            : 0;
          return {
            value,
            keywords: [suffix],
            content: (
              <bdi dir="ltr" {...stylex.props(styles.path, vocab.mono)}>
                <span {...stylex.props(styles.prefix)}>
                  {pathText(value.slice(0, cut))}
                </span>
                <span {...stylex.props(styles.name)}>
                  {pathText(value.slice(cut))}
                </span>
              </bdi>
            ),
          };
        })}
        {...stylex.props(vocab.mono)}
      />
    </FormField>
  );
}
