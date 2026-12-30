import * as stylex from "@stylexjs/stylex";
import {
  useImperativeHandle,
  useRef,
  type ReactElement,
  type ReactNode,
  type Ref,
} from "react";
import { FilePath, pathClips } from "../basic/file-path";
import { FileName, fileNameFrame, splitPath } from "../basic/file-name";
import { FileIcon } from "../basic/file-icon";
import { DiffStat } from "../basic/diff-stat";
import { useHeadingTag } from "../heading-level";
import { RecordButton, RecordGroup } from "../basic/records";
import { color, layout, space, type, weight } from "../tokens.stylex";
import { workspaceLabels } from "../workspace-labels";
import { useClampedText } from "../basic/text-clipping";
import { Tooltip } from "../basic/tooltip";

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
    alignItems: "center",
    alignSelf: "center",
    gap: space.s2,
    fontWeight: weight.medium,
    color: color.foreground,
  },
  fileIcon: { color: color.muted },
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
  toolbarState: {
    flex: "0 0 auto",
    maxInlineSize: "55%",
    marginInlineStart: "auto",
  },
  headingActions: {
    marginInlineStart: "auto",
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    maxWidth: "100%",
  },
});

const parentDirectory = (path: string) => splitPath(path).folder;

export function PreviousPath({
  path,
  label,
}: NonNullable<DiffFileSummary["previous"]>) {
  return (
    <span {...stylex.props(styles.identity)}>
      <span>{label}</span> <FilePath variant="wrap" path={path} />
    </span>
  );
}

const countsLines = ({ binary, added, removed }: DiffFileSummary) =>
  !binary && (added !== 0 || removed !== 0);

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

/** Reveal a shortened path on hover or keyboard focus, including both sides of a move. */
export function DiffFileTooltip({
  file,
  status,
  shortened,
  children,
}: {
  file: Pick<DiffFileSummary, "path" | "previous">;
  status?: string;
  shortened?: boolean;
  children: ReactElement;
}) {
  const { path, previous } = file;
  const sameFolder =
    previous && parentDirectory(previous.path) === parentDirectory(path);
  return (
    <Tooltip
      canOpen={(button) =>
        Boolean(previous || status || shortened) || pathClips(button)
      }
    >
      {children}
      <Tooltip.Content placement="top start">
        <span aria-hidden="true" {...stylex.props(styles.listTooltip)}>
          <FilePath variant="wrap" path={path} />
          {status && !previous && <span>{status}</span>}
          {previous && (
            <PreviousPath
              label={previous.label}
              path={sameFolder ? splitPath(previous.path).name : previous.path}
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
        recordId={file.path}
        onClick={(event) => onSelect(file.path, event.currentTarget)}
      >
        <span
          {...stylex.props(
            fileNameFrame.container,
            styles.listIdentity,
            type.uiMd,
          )}
        >
          <FileIcon path={file.path} {...stylex.props(styles.fileIcon)} />
          <FileName path={file.path} directory={directory} />
        </span>
        {file.previous && (
          <span className="sr-only">
            {" "}
            {file.previous.label} <bdi dir="ltr">{file.previous.path}</bdi>
          </span>
        )}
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
  const { name, folder } = splitPath(file.path);
  const heading = useRef<HTMLHeadingElement>(null);
  useImperativeHandle(ref, () => heading.current!, [Tag]);
  const truncated = useClampedText(
    heading,
    file.path,
    Tag,
    compact ? pathClips : undefined,
  );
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
                ? fileNameFrame.container
                : [styles.clamp, styles.headingName],
              type.uiMd,
            )}
          >
            {compact ? <FileName path={file.path} /> : name}
          </Tag>
          <Tooltip.Content>
            <span dir="ltr">{file.path}</span>
          </Tooltip.Content>
        </Tooltip>
        {compact && <FileState file={file} compact />}
        {children && (
          <div {...stylex.props(styles.headingActions)}>{children}</div>
        )}
      </div>
      {!compact &&
        (folder || file.previous || file.status || countsLines(file)) && (
          <div {...stylex.props(styles.identity)}>
            {folder && (
              <FilePath
                variant="wrap"
                path={folder}
                className={stylex.props(styles.state, type.uiSm).className}
              />
            )}
            <FileState file={file} />
          </div>
        )}
    </div>
  );
}
