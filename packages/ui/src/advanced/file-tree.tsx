import { Copy, FolderOpen } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useId,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import { Button } from "../basic/button";
import { useCopy } from "../clipboard";
import { useContentVisible } from "../content-visibility";
import {
  DiffFileTooltip,
  PreviousPath,
  type DiffFileSummary,
} from "./diff-files";
import { ContextMenu } from "../basic/dropdown";
import { FileIcon } from "../basic/file-icon";
import { handoffFocus } from "../focus";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { MenuActions } from "./menu-actions";
import { Notice } from "../basic/notice";
import { Skeleton, SkeletonGroup, SkeletonList } from "../basic/skeleton";
import { StatusDot } from "../basic/status-dot";
import type { Tone } from "../tone";
import { toneInk } from "../tone-ink";
import { color, layout, weight } from "../tokens.stylex";
import { Tree } from "../basic/tree";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  pane: {
    display: "flex",
    flex: "1 1 0",
    minWidth: 0,
    minHeight: 0,
    flexDirection: "column",
  },
  name: { display: "flex", minWidth: 0 },
  extension: { flexShrink: 0, maxInlineSize: "40%" },
  mark: { display: "grid" },
  more: {
    color: color.muted,
    fontSize: "inherit",
    fontWeight: weight.regular,
  },
  loading: { width: "40%", height: 8 },
  statuses: {
    "--ghost-hang": 1,
    flexShrink: 0,
    maxHeight: "40dvh",
    overflow: "auto",
    paddingInline: layout.compactGutter,
  },
});

export interface FileTreeEntry {
  path: string;
  name: string;
  kind: "file" | "directory" | "symlink";
}

export interface FileTreeDirectory {
  entries?: readonly FileTreeEntry[];
  busy?: boolean;
  more?: { manual?: boolean; onLoad(): void };
  failure?: { message: string; onRetry(): void };
}

export interface FileTreeMark {
  label: string;
  icon?: IconGlyph;
  tone?: Tone;
  previous?: DiffFileSummary["previous"];
}

export interface FileTreeProps {
  locale: string;
  labels: {
    title: string;
    loading: string;
    empty: string;
    retry: string;
    more: string;
    copy: string;
    close: string;
  };
  useDirectory(path: string, enabled: boolean): FileTreeDirectory;
  expanded: readonly string[];
  onExpandedChange(paths: string[]): void;
  currentPath: string | null;
  onOpen(path: string, origin: HTMLElement, restoreFocus: () => boolean): void;
  marks?: ReadonlyMap<string, FileTreeMark>;
  reveal?: {
    label: string;
    onReveal(path: string): Promise<void>;
    failureText(error: unknown): string;
  };
}

type TreeContext = Pick<
  FileTreeProps,
  "useDirectory" | "labels" | "onOpen" | "currentPath" | "marks"
> & { expanded: ReadonlySet<string> };
const Source = createContext<TreeContext | null>(null);

function useTree() {
  const value = use(Source);
  if (!value) throw new Error("Missing FileTree");
  return value;
}

function DirectoryLoader({
  directory,
  open = true,
}: {
  directory: FileTreeDirectory;
  open?: boolean;
}) {
  const { labels } = useTree();
  const { entries, more, busy, failure } = directory;
  if (failure || more?.manual || (entries && !more)) return null;
  return (
    <Tree.Loader
      isLoading={open && (!entries || Boolean(busy))}
      onLoadMore={open ? more?.onLoad : undefined}
    >
      <SkeletonGroup label={labels.loading}>
        <Skeleton {...stylex.props(styles.loading)} />
      </SkeletonGroup>
    </Tree.Loader>
  );
}

function DirectoryFeedback({
  directory,
  focusTarget,
  path,
}: {
  directory: FileTreeDirectory;
  focusTarget: RefObject<HTMLDivElement | null>;
  path?: string;
}) {
  const { labels } = useTree();
  const { entries, more, failure, busy } = directory;
  const action = failure
    ? { label: labels.retry, run: failure.onRetry }
    : more?.manual
      ? { label: labels.more, run: more.onLoad }
      : undefined;
  if (!action && !(path !== undefined && entries && !more && !entries.length)) {
    return null;
  }
  const label = action?.label ?? labels.empty;
  const run = (button: HTMLElement) => {
    const row = button.closest<HTMLElement>('[role="row"]');
    handoffFocus(
      row ?? button,
      focusTarget.current ?? row?.closest<HTMLElement>('[role="treegrid"]'),
    );
    action?.run();
  };
  const content = failure ? (
    <Notice
      status="danger"
      action={{
        label,
        finalFocus: focusTarget,
        onClick: (e) => run(e.currentTarget),
        isPending: busy,
      }}
    >
      {failure.message}
    </Notice>
  ) : action ? (
    <Button
      variant="ghost"
      size="sm"
      className={stylex.props(styles.more).className}
      isPending={busy}
      onClick={(e) => run(e.currentTarget)}
    >
      {label}
    </Button>
  ) : (
    <p role="status">{label}</p>
  );
  if (path === undefined) return content;
  return (
    <Tree.Note id={path + "/"} text={label} isAction={!!action}>
      {content}
    </Tree.Note>
  );
}

function FileLabel({ entry }: { entry: FileTreeEntry }) {
  const { name, kind } = entry;
  const dot = kind === "directory" ? -1 : name.lastIndexOf(".");
  const cut = dot > 0 && dot < name.length - 1 ? dot : name.length;
  return (
    <bdi {...stylex.props(styles.name)}>
      <span data-file-path-part="" {...stylex.props(vocab.truncate)}>
        {name.slice(0, cut)}
      </span>
      {cut < name.length && (
        <span
          data-file-path-part=""
          {...stylex.props(styles.extension, vocab.truncate)}
        >
          {name.slice(cut)}
        </span>
      )}
    </bdi>
  );
}

function Row({
  entry,
  directory,
  open,
}: {
  id: string;
  entry: FileTreeEntry;
  directory?: FileTreeDirectory;
  open?: boolean;
}) {
  const { marks, currentPath, onOpen } = useTree();
  const { path, name, kind } = entry;
  const origin = useRef<HTMLDivElement>(null);
  const markId = useId();
  const mark = marks?.get(path);
  return (
    <Tree.Row
      ref={origin}
      id={path}
      text={name}
      aria-describedby={mark ? markId : undefined}
      data-file-path={path}
      isCurrent={!directory && path === currentPath}
      isBusy={directory?.busy}
      icon={<FileIcon path={path} type={kind} />}
      end={
        mark && (
          <span {...stylex.props(styles.mark, toneInk[mark.tone ?? "default"])}>
            {mark.icon ? <Icon glyph={mark.icon} size="sm" /> : <StatusDot />}
            <span className="sr-only" id={markId}>
              {mark.label}
              {mark.previous && (
                <>
                  {" "}
                  <PreviousPath {...mark.previous} />
                </>
              )}
            </span>
          </span>
        )
      }
      rows={
        directory && (
          <>
            <Items directory={directory} open={open} />
            <DirectoryLoader directory={directory} open={open} />
            <DirectoryFeedback
              directory={directory}
              path={path}
              focusTarget={origin}
            />
          </>
        )
      }
      onOpen={
        directory
          ? undefined
          : (row, returnFocus) => onOpen(path, row, returnFocus)
      }
      render={(row) => (
        <DiffFileTooltip
          file={{ path, previous: mark?.previous }}
          status={mark?.label}
        >
          {row}
        </DiffFileTooltip>
      )}
    >
      <FileLabel entry={entry} />
    </Tree.Row>
  );
}

function Folder({
  entry,
  open,
}: {
  id: string;
  entry: FileTreeEntry;
  open: boolean;
}) {
  const { useDirectory } = useTree();
  const visible = useContentVisible();
  const directory = useDirectory(entry.path, open && visible);
  return (
    <Row id={entry.path} entry={entry} directory={directory} open={open} />
  );
}

function Items({
  directory,
  open = true,
}: {
  directory: FileTreeDirectory;
  open?: boolean;
}) {
  const { expanded } = useTree();
  return (
    <Tree.Rows items={directory.entries ?? []} dependencies={[expanded, open]}>
      {(entry) =>
        entry.kind === "directory" ? (
          <Folder
            id={entry.path}
            entry={entry}
            open={open && expanded.has(entry.path)}
          />
        ) : (
          <Row id={entry.path} entry={entry} />
        )
      }
    </Tree.Rows>
  );
}

function foldersAbove(path: string) {
  const parts = path.split("/").slice(0, -1);
  return parts.map((_, depth) => parts.slice(0, depth + 1).join("/"));
}

export function FileTree({
  locale,
  labels,
  expanded,
  onExpandedChange,
  currentPath,
  useDirectory,
  onOpen,
  marks,
  reveal,
}: FileTreeProps) {
  const visible = useContentVisible();
  const directory = useDirectory("", visible);
  const tree = useRef<HTMLDivElement>(null);
  const folders = useMemo(() => new Set(expanded), [expanded]);
  const [menuPath, setMenuPath] = useState("");
  const [failure, setFailure] = useState<string>();
  const copy = useCopy(menuPath, labels.copy);
  return (
    <Source
      value={{
        labels,
        expanded: folders,
        currentPath,
        useDirectory,
        onOpen,
        marks,
      }}
    >
      <ContextMenu>
        {failure && (
          <div {...stylex.props(styles.statuses)}>
            <Notice
              status="danger"
              action={{
                label: labels.close,
                finalFocus: tree,
                onClick: () => setFailure(undefined),
              }}
            >
              {failure}
            </Notice>
          </div>
        )}
        <ContextMenu.Trigger
          {...stylex.props(styles.pane)}
          onOpenForTarget={(target, trigger) => {
            const row = target.closest<HTMLElement>("[data-file-path]");
            if (!row?.dataset.filePath || !trigger.contains(row)) {
              return false;
            }
            setMenuPath(row.dataset.filePath);
            return true;
          }}
        >
          <Tree
            ref={tree}
            label={labels.title}
            locale={locale}
            expanded={expanded}
            onExpandedChange={onExpandedChange}
            reveal={
              // A file outside the workspace has no row here.
              currentPath && !currentPath.startsWith("/")
                ? { id: currentPath, within: foldersAbove(currentPath) }
                : undefined
            }
            empty={
              !directory.failure &&
              !directory.more?.manual &&
              (directory.entries && !directory.more ? (
                <p role="status">{labels.empty}</p>
              ) : (
                <SkeletonList
                  variant="compact"
                  count={6}
                  label={labels.loading}
                />
              ))
            }
          >
            <Items directory={directory} />
            {directory.entries && <DirectoryLoader directory={directory} />}
          </Tree>
          <div {...stylex.props(styles.statuses)}>
            <DirectoryFeedback directory={directory} focusTarget={tree} />
          </div>
        </ContextMenu.Trigger>
        <ContextMenu.Popover aria-label={menuPath}>
          <ContextMenu.Menu>
            <MenuActions
              items={[
                {
                  id: "copy",
                  icon: Copy,
                  label: labels.copy,
                  onClick: () => void copy(),
                },
                reveal && {
                  id: "reveal",
                  icon: FolderOpen,
                  label: reveal.label,
                  onClick: () =>
                    void reveal
                      .onReveal(menuPath)
                      .catch((error: unknown) =>
                        setFailure(reveal.failureText(error)),
                      ),
                },
              ]}
            />
          </ContextMenu.Menu>
        </ContextMenu.Popover>
      </ContextMenu>
    </Source>
  );
}
