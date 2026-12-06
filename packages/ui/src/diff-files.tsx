import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  useImperativeHandle,
  useRef,
  type ReactNode,
  type Ref,
} from "react";
import { DiffStat } from "./diff-stat";
import { useHeadingTag } from "./heading-level";
import { RecordButton, RecordGroup } from "./records";
import { color, font, layout, space, type, weight } from "./tokens.stylex";
import { Tooltip, useClampedText } from "./tooltip";
import { vocab } from "./vocabulary";

export interface DiffFileSummary {
  path: string;
  /** Omitted when the line counts already say what happened to the file. */
  status?: string;
  added?: number;
  removed?: number;
  binary?: boolean;
  previous?: { path: string; label: string };
}

const styles = stylex.create({
  copy: { display: "grid", gap: space.s1, flex: 1, minWidth: 0 },
  identity: {
    display: "flex",
    alignItems: "baseline",
    flexWrap: "wrap",
    columnGap: space.s3,
    rowGap: space.s1,
    minWidth: 0,
  },
  name: {
    margin: 0,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
    minWidth: 0,
    color: color.fg,
  },
  clamp: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    overflow: "hidden",
  },
  directory: {
    color: color.fgMuted,
    fontFamily: font.mono,
    fontWeight: weight.regular,
    overflowWrap: "anywhere",
    minWidth: 0,
  },
  state: { color: color.fgMuted, fontWeight: weight.regular },
  heading: { display: "grid", gap: space.s1, minWidth: 0 },
  // Use a predictable preferred width so long filenames do not wrap the actions.
  toolbarHeading: {
    contain: "inline-size",
    inlineSize: "9rem",
    flex: "1 1 auto",
  },
  headingLine: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: layout.controlGap,
    minWidth: 0,
  },
  headingName: { flex: "1 1 8rem" },
  toolbarLine: { flexWrap: "nowrap" },
  toolbarName: { flex: "0 1 auto" },
  toolbarState: { flex: "0 0 auto", maxInlineSize: "55%" },
  headingActions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    maxWidth: "100%",
  },
});

const directoryEnd = (path: string) => path.lastIndexOf("/") + 1;

export function DiffFilePath({ path }: { path: string }) {
  return (
    <span dir="ltr" {...stylex.props(styles.directory, type.uiSm)}>
      {path.split("/").map((segment, index, segments) => (
        <Fragment key={index}>
          {segment}
          {index < segments.length - 1 && (
            <>
              {"/"}
              <wbr />
            </>
          )}
        </Fragment>
      ))}
    </span>
  );
}

function FileState({
  file,
  compact,
}: {
  file: DiffFileSummary;
  compact?: boolean;
}) {
  const previous = compact ? undefined : file.previous;
  if (!previous && !file.status && file.binary) return null;
  return (
    <span
      {...stylex.props(
        styles.identity,
        styles.state,
        compact && styles.toolbarState,
        type.uiSm,
      )}
    >
      {previous ? (
        <span {...stylex.props(styles.identity)}>
          <span>{previous.label}</span> <DiffFilePath path={previous.path} />
        </span>
      ) : (
        file.status && <span>{file.status}</span>
      )}
      {!file.binary && <DiffStat added={file.added} removed={file.removed} />}
    </span>
  );
}

export function diffFileRow(
  list: ParentNode,
  path: string,
): HTMLButtonElement | undefined {
  return Array.from(
    list.querySelectorAll<HTMLButtonElement>("[data-diff-file]"),
  ).find((row) => row.dataset.diffFile === path);
}

export function DiffFileList({
  files,
  label,
  currentPath,
  onSelect,
  ref,
}: {
  files: readonly DiffFileSummary[];
  label: string;
  currentPath?: string | null;
  onSelect: (path: string, origin: HTMLButtonElement) => void;
  ref?: Ref<HTMLElement>;
}) {
  return (
    <RecordGroup
      ref={ref}
      variant="list"
      aria-label={label}
      hidden={!files.length}
    >
      {files.map((file) => {
        const cut = directoryEnd(file.path);
        return (
          <RecordButton
            key={file.path}
            title={file.path}
            data-diff-file={file.path}
            aria-current={file.path === currentPath ? "true" : undefined}
            onClick={(event) => onSelect(file.path, event.currentTarget)}
          >
            <span {...stylex.props(styles.copy)}>
              <span {...stylex.props(styles.name, type.uiMd)}>
                {file.path.slice(cut)}
              </span>
              {cut > 0 && <DiffFilePath path={file.path.slice(0, cut - 1)} />}
              <FileState file={file} />
            </span>
          </RecordButton>
        );
      })}
    </RecordGroup>
  );
}

export function DiffFileHeader({
  file,
  compact = false,
  children,
  ref,
}: {
  file: DiffFileSummary;
  compact?: boolean;
  children?: ReactNode;
  ref?: Ref<HTMLHeadingElement>;
}) {
  const Tag = useHeadingTag();
  const cut = directoryEnd(file.path);
  const parentPath = cut > 0 ? file.path.slice(0, cut - 1) : "";
  const heading = useRef<HTMLHeadingElement>(null);
  const directory = useRef<HTMLSpanElement>(null);
  useImperativeHandle(ref, () => heading.current!, [Tag]);
  const nameClipped = useClampedText(heading, file.path, Tag);
  const directoryClipped = useClampedText(
    directory,
    parentPath,
    compact ? "span" : undefined,
  );
  const truncated = nameClipped || (compact && parentPath !== "" && directoryClipped);

  return (
    <div {...stylex.props(styles.heading, compact && styles.toolbarHeading)}>
      <div {...stylex.props(styles.headingLine, compact && styles.toolbarLine)}>
        <Tooltip
          label={<span dir="ltr">{file.path}</span>}
          disabled={!truncated}
        >
          <Tag
            ref={heading}
            aria-label={compact ? file.path : undefined}
            tabIndex={truncated ? 0 : -1}
            {...stylex.props(
              styles.name,
              compact
                ? [styles.toolbarName, vocab.truncate]
                : [styles.clamp, styles.headingName],
              type.uiMd,
            )}
          >
            {file.path.slice(cut)}
          </Tag>
        </Tooltip>
        {compact && <FileState file={file} compact />}
        {children && (
          <div {...stylex.props(styles.headingActions)}>{children}</div>
        )}
      </div>
      {compact && parentPath && (
        <span
          ref={directory}
          dir="ltr"
          aria-hidden="true"
          {...stylex.props(styles.directory, vocab.truncate, type.uiXs)}
        >
          {parentPath}
        </span>
      )}
      {!compact && (
        <>
          {parentPath && <DiffFilePath path={parentPath} />}
          <FileState file={file} />
        </>
      )}
    </div>
  );
}
