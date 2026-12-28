import * as stylex from "@stylexjs/stylex";
import { formatPatch, structuredPatch } from "diff";
import { useMemo, type ReactNode } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { CodeBody, CodeFrame, DiffBody } from "./code-block";
import { DiffFileTooltip } from "./diff-files";
import { Disclosure } from "./disclosure";
import { FileIcon } from "./file-icon";
import { splitPath } from "./file-name";
import { ReviewCounts, ReviewPath, type ReviewFile } from "./review";
import { font, motion, space, surface, type } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  frame: { backgroundColor: surface.canvas },
  heading: {
    display: "flex",
    width: "100%",
    minWidth: 0,
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s2,
    fontFamily: font.sans,
  },
  toggle: {
    textAlign: "start",
    backgroundColor: { default: "transparent", ":hover": surface.hover },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  diff: { display: "flex", flexDirection: "column", minWidth: 0, minHeight: 0 },
});

export interface PatchFile extends Pick<
  ReviewFile,
  "path" | "previous" | "status" | "added" | "removed" | "patch"
> {
  excerpt?: boolean;
}

export interface PatchPreviewProps {
  files: readonly PatchFile[];
  omitSingleHeading?: boolean;
}

function PatchSection({
  file,
  children,
}: {
  file: PatchFile;
  children?: ReactNode;
}) {
  const label = (
    <>
      <FileIcon
        path={file.path}
        size="md"
        {...stylex.props(vocab.muted, vocab.hold)}
      />
      <ReviewPath {...file} />
      <ReviewCounts {...file} />
    </>
  );
  if (!children)
    return (
      <DiffFileTooltip file={file}>
        <div
          tabIndex={file.previous ? 0 : undefined}
          data-focus-inset=""
          {...stylex.props(styles.heading, type.uiMd)}
        >
          {label}
        </div>
      </DiffFileTooltip>
    );
  return (
    <Disclosure defaultOpen className={stylex.props(vocab.min).className}>
      <Disclosure.Heading>
        <DiffFileTooltip file={file}>
          <Disclosure.Trigger
            render={<ButtonPrimitive />}
            type="button"
            data-focus-inset=""
            className={
              stylex.props(styles.heading, styles.toggle, type.uiMd).className
            }
          >
            {label}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </DiffFileTooltip>
      </Disclosure.Heading>
      <Disclosure.Content>
        <div {...stylex.props(styles.diff, type.code, vocab.previewHeight)}>
          {children}
        </div>
      </Disclosure.Content>
    </Disclosure>
  );
}

function patchBody({ patch, path, excerpt }: PatchFile) {
  return (
    patch && (
      <DiffBody patch={patch} label={path} layout="unified" excerpt={excerpt} />
    )
  );
}

export function PatchPreview({ files, omitSingleHeading }: PatchPreviewProps) {
  if (!files.length) return null;
  if (omitSingleHeading && files.length === 1 && files[0]?.patch) {
    return (
      <CodeFrame bounded styles={vocab.previewHeight}>
        {patchBody(files[0])}
      </CodeFrame>
    );
  }
  return (
    <CodeFrame>
      {files.map((file) => (
        <PatchSection key={file.path} file={file}>
          {patchBody(file)}
        </PatchSection>
      ))}
    </CodeFrame>
  );
}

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
  const file: PatchFile = {
    path,
    status:
      before === undefined
        ? labels.created
        : change
          ? undefined
          : labels.rewritten,
    ...change,
    excerpt: true,
  };
  return (
    <CodeFrame styles={styles.frame}>
      <PatchSection file={file}>
        {change ? (
          patchBody(file)
        ) : (
          <CodeBody
            label={path}
            language={splitPath(path).name.split(".").at(-1)}
          >
            {after}
          </CodeBody>
        )}
      </PatchSection>
    </CodeFrame>
  );
}
