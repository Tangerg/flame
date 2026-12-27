import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  useImperativeHandle,
  useRef,
  type ReactElement,
  type ReactNode,
  type Ref,
} from "react";
import { FileIcon } from "./file-icon";
import { DiffStat } from "./diff-stat";
import { useHeadingTag } from "./heading-level";
import { RecordButton, RecordGroup } from "./records";
import { color, font, layout, space, type, weight } from "./tokens.stylex";
import { vocab } from "./vocabulary";
import { workspaceLabels } from "./workspace-labels";
import { Tooltip, useClampedText } from "./tooltip";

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
  listIdentity: {
    display: "flex",
    alignItems: "baseline",
    alignSelf: "center",
    gap: space.s2,
    flex: 1,
    minWidth: 0,
  },
  fileIcon: { alignSelf: "center", color: color.muted },
  inlineDirectory: {
    flexShrink: 0,
    minWidth: 0,
    maxInlineSize: "42%",
    color: color.muted,
  },
  listTooltip: { display: "grid", gap: space.s1 },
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
    color: color.foreground,
  },
  clamp: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    overflow: "hidden",
  },
  directory: {
    color: color.muted,
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    fontWeight: weight.regular,
    overflowWrap: "anywhere",
    minWidth: 0,
  },
  state: { color: color.muted, fontWeight: weight.regular },
  listState: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "end",
    alignItems: "baseline",
    alignSelf: "center",
    gap: space.s2,
    maxInlineSize: "45%",
    minInlineSize: 0,
    overflowWrap: "anywhere",
  },
  heading: { display: "grid", gap: space.s1, minWidth: 0 },
  headingLine: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: layout.controlGap,
    minWidth: 0,
  },
  headingName: { flex: "1 1 8rem" },
  toolbarLine: { flexWrap: "nowrap", alignItems: "baseline" },
  toolbarName: { flex: "0 1 auto", maxInlineSize: "70%" },
  toolbarDirectory: { flex: "1 1 0", minWidth: 0 },
  toolbarState: {
    flex: "0 0 auto",
    maxInlineSize: "55%",
    marginInlineStart: "auto",
  },
  headingActions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    maxWidth: "100%",
  },
});

const directoryEnd = (path: string) => path.lastIndexOf("/") + 1;
const parentDirectory = (path: string) =>
  path.slice(0, Math.max(0, directoryEnd(path) - 1));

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

function PreviousPath({
  path,
  label,
}: NonNullable<DiffFileSummary["previous"]>) {
  return (
    <span {...stylex.props(styles.identity)}>
      <span>{label}</span> <DiffFilePath path={path} />
    </span>
  );
}

/** A binary file has no lines, and a pure rename changed none. */
const countsLines = ({ binary, previous, added, removed }: DiffFileSummary) =>
  !binary && (!previous || added !== 0 || removed !== 0);

function FileState({
  file,
  compact,
}: {
  file: DiffFileSummary;
  compact?: boolean;
}) {
  const previous = compact ? undefined : file.previous;
  const counted = countsLines(file);
  if (!previous && !file.status && !counted) return null;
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
        <PreviousPath {...previous} />
      ) : (
        file.status && <span>{file.status}</span>
      )}
      {counted && <DiffStat added={file.added} removed={file.removed} />}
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

/** Reveal a shortened path on hover or keyboard focus, including both sides of a move. */
export function DiffFileTooltip({
  file,
  shortened,
  children,
}: {
  file: Pick<DiffFileSummary, "path" | "previous">;
  shortened?: boolean;
  children: ReactElement;
}) {
  const { path, previous } = file;
  const sameFolder =
    previous && parentDirectory(previous.path) === parentDirectory(path);
  return (
    <Tooltip
      canOpen={(button) =>
        Boolean(previous) ||
        Boolean(shortened) ||
        [...button.querySelectorAll<HTMLElement>("[data-diff-path-part]")].some(
          (part) => part.scrollWidth > part.clientWidth,
        )
      }
    >
      {children}
      <Tooltip.Content placement="top start">
        <span aria-hidden="true" {...stylex.props(styles.listTooltip)}>
          <DiffFilePath path={path} />
          {previous && (
            <PreviousPath
              label={previous.label}
              path={
                sameFolder
                  ? previous.path.slice(directoryEnd(previous.path))
                  : previous.path
              }
            />
          )}
        </span>
      </Tooltip.Content>
    </Tooltip>
  );
}

function DiffFileListRow({
  file,
  directory,
  onSelect,
}: {
  file: DiffFileSummary;
  directory: string;
  onSelect: (path: string, origin: HTMLButtonElement) => void;
}) {
  const parent = parentDirectory(file.path);
  const counted = countsLines(file);
  return (
    <DiffFileTooltip
      file={file}
      shortened={Boolean(parent && directory !== parent)}
    >
      <RecordButton
        data-diff-file={file.path}
        onClick={(event) => onSelect(file.path, event.currentTarget)}
      >
        <span className="sr-only">
          <bdi dir="ltr">{file.path}</bdi>
          {file.previous && (
            <>
              {" "}
              {file.previous.label} <bdi dir="ltr">{file.previous.path}</bdi>
            </>
          )}
        </span>
        <span aria-hidden="true" {...stylex.props(styles.listIdentity)}>
          <FileIcon path={file.path} {...stylex.props(styles.fileIcon)} />
          <span
            dir="ltr"
            data-diff-path-part=""
            {...stylex.props(styles.name, type.uiMd, vocab.truncate)}
          >
            {file.path.slice(directoryEnd(file.path))}
          </span>
          {directory && (
            <span
              dir="ltr"
              data-diff-path-part=""
              {...stylex.props(
                styles.inlineDirectory,
                type.uiSm,
                vocab.truncate,
              )}
            >
              {directory}
            </span>
          )}
        </span>
        {(file.status || counted) && (
          <span {...stylex.props(styles.listState, styles.state, type.uiSm)}>
            {file.status && <span>{file.status}</span>}
            {counted && <DiffStat added={file.added} removed={file.removed} />}
          </span>
        )}
      </RecordButton>
    </DiffFileTooltip>
  );
}

export function DiffFileList({
  files,
  label,
  onSelect,
  ref,
}: {
  files: readonly DiffFileSummary[];
  label: string;
  onSelect: (path: string, origin: HTMLButtonElement) => void;
  ref?: Ref<HTMLElement>;
}) {
  // Git paths use slash separators. A root prefix preserves literal backslashes.
  const directories = workspaceLabels(
    files.map(({ path }) => `/${parentDirectory(path)}`),
  );
  return (
    <RecordGroup
      ref={ref}
      variant="list"
      data-focus-inset=""
      aria-label={label}
      hidden={!files.length}
    >
      {files.map((file) => {
        const parent = parentDirectory(file.path);
        return (
          <DiffFileListRow
            key={file.path}
            file={file}
            directory={
              directories.get(`/${parent}`)?.replace(/^\//, "") ?? parent
            }
            onSelect={onSelect}
          />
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
  const parentPath = parentDirectory(file.path);
  const heading = useRef<HTMLHeadingElement>(null);
  const directory = useRef<HTMLSpanElement>(null);
  useImperativeHandle(ref, () => heading.current!, [Tag]);
  const nameClipped = useClampedText(heading, file.path, Tag);
  const directoryClipped = useClampedText(
    directory,
    parentPath,
    compact ? "span" : undefined,
  );
  const truncated =
    nameClipped || (compact && parentPath !== "" && directoryClipped);

  return (
    <div {...stylex.props(styles.heading)}>
      <div {...stylex.props(styles.headingLine, compact && styles.toolbarLine)}>
        <Tooltip disabled={!truncated}>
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
          <Tooltip.Content>
            <span dir="ltr">{file.path}</span>
          </Tooltip.Content>
        </Tooltip>
        {compact && parentPath && (
          <span
            ref={directory}
            dir="ltr"
            aria-hidden="true"
            {...stylex.props(
              styles.directory,
              styles.toolbarDirectory,
              vocab.truncate,
              type.uiXs,
            )}
          >
            {parentPath}
          </span>
        )}
        {compact && <FileState file={file} compact />}
        {children && (
          <div {...stylex.props(styles.headingActions)}>{children}</div>
        )}
      </div>
      {!compact && (
        <>
          {parentPath && <DiffFilePath path={parentPath} />}
          <FileState file={file} />
        </>
      )}
    </div>
  );
}
