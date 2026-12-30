import * as stylex from "@stylexjs/stylex";
import type { CodeActionLabels } from "../code-actions";
import { CodeWrapButton, DiffBody } from "./code-block";
import {
  DiffFileHeader,
  PreviousPath,
  type DiffFileSummary,
} from "./diff-files";
import { DiffLayoutButton, useDiffWidth } from "./diff-layout";
import { Metadata } from "../basic/metadata";
import { RecordActions } from "./record-panel";
import type { DiffSourceProps } from "./source-renderers";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  reader: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    minWidth: 0,
  },
});

export type PatchPart =
  | { kind: "comparison" | "single"; source: string }
  | { kind: "binary" }
  | { kind: "metadata" };

export interface PatchReaderFile extends DiffFileSummary {
  patches: readonly PatchPart[];
}

export interface PatchReaderProps {
  file: PatchReaderFile;
  layout: DiffSourceProps["layout"];
  onLayoutChange(layout: DiffSourceProps["layout"]): void;
  labels: Pick<CodeActionLabels, "wrap" | "unwrap"> & {
    split: string;
    binary: string;
    noTextChanges: string;
  };
  inRecord?: boolean;
}

export function PatchReader({
  file,
  layout,
  onLayoutChange,
  labels,
  inRecord,
}: PatchReaderProps) {
  const { patches } = file;
  const { measure, canSplit } = useDiffWidth();
  const comparable = patches.some((part) => part.kind === "comparison");
  const split = comparable && canSplit && layout === "split";
  const actions = patches.some((part) => "source" in part) && (
    <>
      {comparable && (
        <DiffLayoutButton
          label={labels.split}
          canSplit={canSplit}
          split={split}
          onChange={(next) => onLayoutChange(next ? "split" : "unified")}
        />
      )}
      <CodeWrapButton labels={labels} />
    </>
  );
  return (
    <div
      data-slot="patch-reader"
      ref={measure}
      {...stylex.props(styles.reader)}
    >
      {inRecord ? (
        <>
          {actions && <RecordActions>{actions}</RecordActions>}
          {file.previous && (
            <Metadata>
              <PreviousPath {...file.previous} />
            </Metadata>
          )}
        </>
      ) : (
        <DiffFileHeader file={file}>{actions}</DiffFileHeader>
      )}
      {patches.map((part, index) => {
        const key = file.path + ":" + index;
        if (part.kind === "binary") {
          return <Metadata key={key}>{labels.binary}</Metadata>;
        }
        if (part.kind === "metadata") {
          return file.previous ? null : (
            <Metadata key={key}>{labels.noTextChanges}</Metadata>
          );
        }
        return (
          <DiffBody
            key={key}
            patch={part.source}
            label={file.path}
            layout={split && part.kind === "comparison" ? "split" : "unified"}
          />
        );
      })}
    </div>
  );
}
