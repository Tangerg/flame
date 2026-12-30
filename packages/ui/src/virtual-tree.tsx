import {
  ChevronDown,
  ChevronRight,
  Copy,
  FolderOpen,
} from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import {
  Button as TreeButton,
  Collection,
  I18nProvider,
  type Key,
  Tree,
  TreeItem,
  TreeItemContent,
  TreeLoadMoreItem,
  Virtualizer,
} from "react-aria-components";
import { Button } from "./button";
import { useCopy } from "./clipboard";
import { useContentVisible } from "./content-visibility";
import {
  DiffFileTooltip,
  PreviousPath,
  type DiffFileSummary,
} from "./diff-files";
import { ContextMenu } from "./dropdown";
import { FileIcon } from "./file-icon";
import { FileTreeLayout, TreeScrollPort, useReveal } from "./file-tree-focus";
import { fileTreeStyles as styles, treeDepth } from "./file-tree.styles";
import { handoffFocus } from "./focus";
import { Icon, type IconGlyph } from "./font-scale";
import { isImeKey } from "./keyboard";
import { MenuActions } from "./menu-actions";
import { Notice } from "./notice";
import { Skeleton, SkeletonGroup, SkeletonList } from "./skeleton";
import { StatusDot } from "./status-dot";
import type { Tone } from "./tone";
import { toneInk } from "./tone-ink";
import { vocab } from "./vocabulary";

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

const ROWS = { estimatedRowHeight: 28 };
type TreeContext = Pick<
  FileTreeProps,
  "useDirectory" | "labels" | "onOpen" | "currentPath" | "marks"
> & {
  expanded: ReadonlySet<Key>;
  restoreFileFocus: RefObject<((path: string) => boolean) | null>;
};
const Source = createContext<TreeContext | null>(null);

function useTree() {
  const value = use(Source);
  if (!value) throw new Error("Missing FileTree");
  return value;
}

function DirectoryStatusRow({
  level,
  children,
}: {
  level: number;
  children: ReactNode;
}) {
  return (
    <div {...stylex.props(styles.row, styles.content)} style={treeDepth(level)}>
      <div {...stylex.props(styles.feedback)}>{children}</div>
    </div>
  );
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
    <TreeLoadMoreItem
      isLoading={open && (!entries || Boolean(busy))}
      onLoadMore={open ? more?.onLoad : undefined}
    >
      {({ level }) => (
        <DirectoryStatusRow level={level}>
          <SkeletonGroup label={labels.loading}>
            <Skeleton {...stylex.props(styles.loading)} />
          </SkeletonGroup>
        </DirectoryStatusRow>
      )}
    </TreeLoadMoreItem>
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
    <TreeItem
      id={path + "/"}
      textValue={label}
      isDisabled={!action}
      focusMode={action ? "child" : undefined}
    >
      <TreeItemContent>
        {({ level }) => (
          <DirectoryStatusRow level={level}>{content}</DirectoryStatusRow>
        )}
      </TreeItemContent>
    </TreeItem>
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
  const { marks, restoreFileFocus, currentPath, onOpen } = useTree();
  const { path, name, kind } = entry;
  const origin = useRef<HTMLDivElement>(null);
  const markId = useId();
  const mark = marks?.get(path);
  const current = !directory && path === currentPath;
  return (
    <TreeItem
      ref={origin}
      id={path}
      textValue={name}
      aria-label={name}
      data-file-path={path}
      data-focus-inset=""
      hasChildItems={!!directory}
      className={({ isHovered }) =>
        stylex.props(
          styles.row,
          current && styles.chosen,
          isHovered && (current ? styles.hoverChosen : styles.hover),
        ).className ?? ""
      }
      render={(props) => (
        <DiffFileTooltip
          file={{ path, previous: mark?.previous }}
          status={mark?.label}
        >
          <div
            {...props}
            aria-describedby={mark ? markId : undefined}
            aria-current={current || undefined}
          />
        </DiffFileTooltip>
      )}
      onAction={
        directory
          ? undefined
          : () => {
              if (origin.current) {
                onOpen(
                  path,
                  origin.current,
                  () => restoreFileFocus.current?.(path) ?? false,
                );
              }
            }
      }
    >
      <TreeItemContent>
        {({ isExpanded, level }) => (
          <div
            aria-busy={directory?.busy || undefined}
            {...stylex.props(styles.content)}
            style={treeDepth(level)}
          >
            {directory ? (
              <TreeButton slot="chevron" {...stylex.props(styles.expand)}>
                <Icon
                  glyph={isExpanded ? ChevronDown : ChevronRight}
                  size="xs"
                />
              </TreeButton>
            ) : (
              <FileIcon path={path} type={kind} />
            )}
            <FileLabel entry={entry} />
            {mark && (
              <span
                {...stylex.props(styles.mark, toneInk[mark.tone ?? "default"])}
              >
                {mark.icon ? (
                  <Icon glyph={mark.icon} size="sm" />
                ) : (
                  <StatusDot />
                )}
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
            )}
          </div>
        )}
      </TreeItemContent>
      {directory && (
        <>
          <Items directory={directory} open={open} />
          <DirectoryLoader directory={directory} open={open} />
          <DirectoryFeedback
            directory={directory}
            path={path}
            focusTarget={origin}
          />
        </>
      )}
    </TreeItem>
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
    <Collection items={directory.entries ?? []} dependencies={[expanded, open]}>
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
    </Collection>
  );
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
  const restoreFileFocus = useRef<(path: string) => boolean>(null);
  const keys = useMemo(() => new Set<Key>(expanded), [expanded]);
  const rows = useMemo(() => new FileTreeLayout(), []);
  const follow = useReveal(tree, rows, currentPath, expanded, onExpandedChange);
  const [menuPath, setMenuPath] = useState("");
  const [failure, setFailure] = useState<string>();
  const copy = useCopy(menuPath, labels.copy);
  const onTreeKey = (event: KeyboardEvent<HTMLDivElement>) => {
    if (
      event.defaultPrevented ||
      event.altKey ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey ||
      isImeKey(event.nativeEvent) ||
      !["Enter", "ArrowLeft", "ArrowRight"].includes(event.key)
    ) {
      return;
    }
    const row = event.target;
    if (
      row instanceof HTMLElement &&
      row.ownerDocument.activeElement === row &&
      tree.current?.contains(row) &&
      row.matches('[role="row"][data-file-path]') &&
      !(event.key === "Enter" && row.hasAttribute("data-has-child-items"))
    ) {
      event.preventDefault();
    }
  };
  return (
    <I18nProvider locale={locale}>
      <Source
        value={{
          labels,
          expanded: keys,
          currentPath,
          useDirectory,
          onOpen,
          marks,
          restoreFileFocus,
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
            onKeyDownCapture={onTreeKey}
            onOpenForTarget={(target, trigger) => {
              const row = target.closest<HTMLElement>("[data-file-path]");
              if (!row?.dataset.filePath || !trigger.contains(row)) {
                return false;
              }
              setMenuPath(row.dataset.filePath);
              return true;
            }}
          >
            <Virtualizer
              layout={rows}
              layoutOptions={ROWS}
              shouldObserveItemSize
            >
              <Tree
                ref={tree}
                render={(props, { state }) => (
                  <TreeScrollPort
                    {...props}
                    state={state}
                    tree={tree}
                    restoreFileFocus={restoreFileFocus}
                    onArranged={follow.arrange}
                  />
                )}
                aria-label={labels.title}
                expandedKeys={keys}
                onExpandedChange={(next) => {
                  follow.cancel();
                  onExpandedChange([...next].map(String));
                }}
                selectionMode="none"
                renderEmptyState={() =>
                  directory.failure || directory.more?.manual ? null : (
                    <div {...stylex.props(styles.empty)}>
                      {directory.entries && !directory.more ? (
                        <p role="status">{labels.empty}</p>
                      ) : (
                        <SkeletonList
                          variant="compact"
                          count={6}
                          label={labels.loading}
                        />
                      )}
                    </div>
                  )
                }
                {...stylex.props(styles.tree)}
              >
                <Items directory={directory} />
                {directory.entries && <DirectoryLoader directory={directory} />}
              </Tree>
            </Virtualizer>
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
    </I18nProvider>
  );
}
