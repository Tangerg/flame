import * as stylex from "@stylexjs/stylex";
import { formatPatch, structuredPatch } from "diff";
import { useMemo } from "react";
import { CodeBody, CodeFrame, DiffBody } from "./code-block";
import { FileIcon } from "./file-icon";
import { splitPath } from "./file-name";
import { ReviewCounts, ReviewPath } from "./review";
import { font, space, surface, type } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  frame: { backgroundColor: surface.canvas },
  heading: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s2,
    fontFamily: font.sans,
  },
});

// The search for an edit between unrelated texts is quadratic.
const BUDGET = { maxEditLength: 1024 };

function linesChanged(path: string, before: string, after: string) {
  const { name } = splitPath(path);
  const patch = structuredPatch(
    `a/${name}`,
    `b/${name}`,
    before,
    after,
    undefined,
    undefined,
    BUDGET,
  );
  if (!patch) return;
  const lines = patch.hunks.flatMap(({ lines }) => lines);
  const count = (mark: string) =>
    lines.filter((line) => line.startsWith(mark)).length;
  return {
    patch: lines.length > 0 ? formatPatch(patch) : undefined,
    added: count("+"),
    removed: count("-"),
  };
}

export interface FileEditProps {
  path: string;
  /** Absent for a file that does not exist yet. */
  before?: string;
  after: string;
  labels: {
    /** The file does not exist yet. */
    created: string;
    /** Too much changes to show single lines, so the whole new text stands there. */
    rewritten: string;
  };
}

/** What an edit would do to a file. */
export function FileEdit({ path, before, after, labels }: FileEditProps) {
  const change = useMemo(
    () => linesChanged(path, before ?? "", after),
    [path, before, after],
  );
  const { name } = splitPath(path);
  return (
    <CodeFrame styles={styles.frame}>
      <div {...stylex.props(styles.heading, type.uiMd)}>
        <FileIcon
          path={path}
          size="md"
          {...stylex.props(vocab.muted, vocab.hold)}
        />
        <ReviewPath
          path={path}
          status={
            before === undefined
              ? labels.created
              : change
                ? undefined
                : labels.rewritten
          }
        />
        <ReviewCounts
          path={path}
          added={change?.added}
          removed={change?.removed}
        />
      </div>
      {change ? (
        change.patch && (
          // Whoever proposed the edit may know only a part of the file.
          <DiffBody
            patch={change.patch}
            label={path}
            layout="unified"
            excerpt
          />
        )
      ) : (
        <CodeBody label={path} language={name.split(".").at(-1)}>
          {after}
        </CodeBody>
      )}
    </CodeFrame>
  );
}
