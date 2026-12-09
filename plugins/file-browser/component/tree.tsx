import {
  failureText,
  type CapturedWorkspaceFiles,
  type DirectoryEntry,
  type Translate,
  type WorkspaceTreeChange,
} from "@flame/component-sdk";
import {
  ChevronDown,
  ChevronRight,
  Copy,
  File,
  Folder,
  FolderOpen,
} from "@flame/icons/react";
import {
  Button,
  ContextMenu,
  Icon,
  Tooltip,
  handoffFocus,
  isImeKey,
  useContentVisible,
  useCopy,
  Label,
} from "@flame/ui";
import {
  color,
  font,
  fontSize,
  layout,
  radius,
  space,
  surface,
} from "@flame/ui/tokens.stylex";
import {
  type ComponentPropsWithRef,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  createContext,
  useContext,
  useId,
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  TreeButton,
  Collection,
  I18nProvider,
  type Key,
  ListLayout,
  Tree,
  TreeItem,
  TreeItemContent,
  TreeLoadMoreItem,
  Virtualizer,
} from "@flame/ui/virtual-tree";

const styles = {
  tree: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "auto",
    paddingBlock: layout.compactGutter,
  },
  row: {
    marginInline: layout.controlGap,
    borderRadius: radius.row,
  },
  rowContent: {
    display: "grid",
    gridTemplateColumns: "var(--icon-xs) var(--icon-sm) minmax(0, 1fr)",
    alignContent: "center",
    alignItems: "center",
    gap: space.s1_5,
    minHeight: "2rem",
    paddingBlock: space.s1,
    fontSize: fontSize.uiSm,
    color: color.foreground,
  },
  firstLine: { display: "flex", alignItems: "center", height: "1lh" },
  copy: {
    display: "flex",
    alignItems: "center",
    gap: space.s3,
    minWidth: 0,
  },
  identity: {
    display: "flex",
    flex: 1,
    minWidth: 0,
  },
  ellipsis: {
    minWidth: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  extension: { flexShrink: 0, maxInlineSize: "40%" },
  state: {
    maxInlineSize: "40%",
    color: color.muted,
    fontSize: fontSize.uiXs,
    textAlign: "end",
  },
  tooltip: { display: "grid", gap: space.s1 },
  tooltipPath: { fontFamily: font.mono },
  feedback: { gridColumn: "3 / -1", overflowWrap: "anywhere" },
  statuses: {
    flexShrink: 0,
    maxHeight: "40vh",
    overflow: "auto",
    paddingInline: layout.compactGutter,
  },
} satisfies Record<string, CSSProperties>;

class FileTreeLayout extends ListLayout<unknown> {
  protected override shouldInvalidateEverything(
    context: Parameters<ListLayout<unknown>["update"]>[0],
  ): boolean {
    const { heightChanged, widthChanged } = context;
    return super.shouldInvalidateEverything(
      heightChanged && !widthChanged
        ? { ...context, sizeChanged: false }
        : context,
    );
  }
}

type TreeContext = {
  files: CapturedWorkspaceFiles;
  t: Translate;
  changes: ReadonlyMap<string, WorkspaceTreeChange>;
  changedFolders: ReadonlySet<string>;
  restoreFileFocus: RefObject<((path: string) => boolean) | null>;
};
const Source = createContext<TreeContext | null>(null);

function useTree() {
  const value = useContext(Source);
  if (!value) throw new Error("File tree requires a workspace");
  return value;
}

function useDirectory(path: string, enabled: boolean) {
  const { files } = useTree();
  const visible = useContentVisible();
  const directory = files.useDirectory(path, enabled && visible);
  const entries = new Map<string, DirectoryEntry>();
  for (const page of directory.pages ?? [])
    for (const entry of page.data) entries.set(entry.path, entry);
  return {
    ...directory,
    entries: [...entries.values()].sort(
      (left, right) =>
        Number(right.type === "dir") - Number(left.type === "dir") ||
        left.name.localeCompare(right.name),
    ),
    last: directory.pages?.at(-1),
  };
}

type Directory = ReturnType<typeof useDirectory>;

function treeRowInsets(level: number): CSSProperties {
  const inset = `calc(${layout.compactGutter} - ${layout.controlGap})`;
  return {
    paddingInlineStart: `calc(${inset} + ${level - 1} * (var(--icon-xs) + ${space.s1_5}))`,
    paddingInlineEnd: inset,
  };
}

function DirectoryStatusRow({
  level,
  children,
}: {
  level: number;
  children: ReactNode;
}) {
  return (
    <div
      style={{ ...styles.row, ...styles.rowContent, ...treeRowInsets(level) }}
    >
      <div style={styles.feedback}>{children}</div>
    </div>
  );
}

function DirectoryLoader({
  directory,
  branchOpen,
}: {
  directory: Directory;
  branchOpen?: boolean;
}) {
  const { t } = useTree();
  const firstPage = branchOpen !== undefined && !directory.last;
  if (
    (!firstPage && !directory.hasNextPage) ||
    directory.isError ||
    directory.last?.coverage.budgetExhausted
  ) {
    return null;
  }
  return (
    <TreeLoadMoreItem
      isLoading={
        branchOpen !== false &&
        (firstPage ? directory.isPending : directory.isFetchingNextPage)
      }
      onLoadMore={
        directory.hasNextPage && branchOpen !== false
          ? () => void directory.fetchNextPage()
          : undefined
      }
    >
      {({ level }) => (
        <DirectoryStatusRow level={level}>
          <div role="status">{t("loading")}</div>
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
  directory: Directory;
  focusTarget: RefObject<HTMLDivElement | null>;
  path?: string;
}) {
  const { t } = useTree();
  const { isError, isFetchNextPageError, hasNextPage, last, entries } =
    directory;
  const action = isError
    ? "retry"
    : hasNextPage && last?.coverage.budgetExhausted
      ? "more"
      : undefined;
  if (
    !action &&
    !(path !== undefined && last && !hasNextPage && !entries.length)
  )
    return null;
  const label = t(action ?? "empty");
  const content = (
    <>
      {isError && (
        <p role="alert">
          {failureText(
            directory.error,
            t(last ? "refreshFailed" : "readFailed"),
          )}
        </p>
      )}
      {action ? (
        <Button
          onClick={(event) => {
            const button = event.currentTarget;
            if (path === undefined) {
              handoffFocus(button, focusTarget.current);
            } else {
              handoffFocus(
                button.closest<HTMLElement>('[role="row"]') ?? button,
                focusTarget.current ??
                  button.closest<HTMLElement>('[role="treegrid"]'),
              );
            }
            void (isError && !isFetchNextPageError
              ? directory.refetch()
              : directory.fetchNextPage());
          }}
          variant="ghost"
        >
          {label}
        </Button>
      ) : (
        <p role="status">{label}</p>
      )}
    </>
  );
  if (path === undefined) return content;
  return (
    <TreeItem
      id={`${path}/`}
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

function Item({
  entry,
  expanded,
  ancestorsExpanded,
  currentPath,
}: {
  id: string;
  entry: DirectoryEntry;
  expanded: ReadonlySet<Key>;
  ancestorsExpanded: boolean;
  currentPath: string | null;
}) {
  const { files, t, changes, changedFolders, restoreFileFocus } = useTree();
  const origin = useRef<HTMLDivElement>(null);
  const changeId = useId();
  const previousId = `${changeId}-previous`;
  const folder = entry.type === "dir";
  const open = folder && ancestorsExpanded && expanded.has(entry.path);
  const directory = useDirectory(entry.path, open);
  const change = changes.get(entry.path);
  const changedBelow = folder && !change && changedFolders.has(entry.path);
  const status = change
    ? t(change.change)
    : changedBelow
      ? t("below")
      : undefined;
  const previous = change?.previousPath;
  const previousPath = previous && (
    <>
      {t("previousPath")}{" "}
      <bdi dir="ltr" style={styles.tooltipPath}>
        {previous}
      </bdi>
    </>
  );
  const descriptionIds =
    status && (previous ? `${changeId} ${previousId}` : changeId);
  const current = !folder && entry.path === currentPath;
  const dot = folder ? -1 : entry.name.lastIndexOf(".");
  const hasExtension = dot > 0 && dot < entry.name.length - 1;
  const name = hasExtension ? entry.name.slice(0, dot) : entry.name;
  const extension = hasExtension ? entry.name.slice(dot) : "";
  return (
    <TreeItem
      ref={origin}
      id={entry.path}
      textValue={entry.name}
      aria-label={entry.name}
      aria-describedby={descriptionIds}
      data-file-path={entry.path}
      data-focus-inset=""
      hasChildItems={folder}
      style={({ isHovered }) => ({
        ...styles.row,
        backgroundColor: current
          ? isHovered
            ? surface.selectedHover
            : surface.selected
          : isHovered
            ? surface.hover
            : undefined,
      })}
      render={(props) => (
        <Tooltip
          canOpen={(row) =>
            Boolean(previous) ||
            [...row.querySelectorAll<HTMLElement>("[data-file-text]")].some(
              (part) => part.scrollWidth > part.clientWidth,
            )
          }
        >
          <div {...props} aria-current={current || undefined} />
          <Tooltip.Content placement="top start">
            <span aria-hidden="true" style={styles.tooltip}>
              <bdi dir="ltr" style={styles.tooltipPath}>
                {entry.path}
              </bdi>
              {previousPath ? (
                <span>{previousPath}</span>
              ) : (
                status && <span>{status}</span>
              )}
            </span>
          </Tooltip.Content>
        </Tooltip>
      )}
      onAction={
        folder
          ? undefined
          : () => {
              if (!origin.current) return;
              files.open(
                entry.path,
                origin.current,
                () => restoreFileFocus.current?.(entry.path) ?? false,
              );
            }
      }
    >
      <TreeItemContent>
        {({ isExpanded, level }) => (
          <div
            aria-busy={folder && directory.isFetching ? true : undefined}
            style={{ ...styles.rowContent, ...treeRowInsets(level) }}
          >
            {folder ? (
              <TreeButton slot="chevron" style={styles.firstLine}>
                <Icon
                  glyph={isExpanded ? ChevronDown : ChevronRight}
                  size="xs"
                />
              </TreeButton>
            ) : (
              <span aria-hidden="true" />
            )}
            <span style={styles.firstLine}>
              <Icon glyph={folder ? Folder : File} size="sm" />
            </span>
            <div style={styles.copy}>
              <bdi style={styles.identity}>
                <span data-file-text="" style={styles.ellipsis}>
                  {name}
                </span>
                {extension && (
                  <span
                    data-file-text=""
                    style={{ ...styles.ellipsis, ...styles.extension }}
                  >
                    {extension}
                  </span>
                )}
              </bdi>
              {previousPath && (
                <span id={previousId} className="sr-only">
                  {previousPath}
                </span>
              )}
              {status && (
                <span
                  id={changeId}
                  data-file-text=""
                  style={{ ...styles.ellipsis, ...styles.state }}
                >
                  {status}
                </span>
              )}
            </div>
          </div>
        )}
      </TreeItemContent>
      {folder && (
        <>
          <Collection
            items={directory.entries}
            dependencies={[expanded, open, currentPath]}
          >
            {(child) => (
              <Item
                id={child.path}
                entry={child}
                expanded={expanded}
                ancestorsExpanded={open}
                currentPath={currentPath}
              />
            )}
          </Collection>
          <DirectoryLoader directory={directory} branchOpen={open} />
          <DirectoryFeedback
            directory={directory}
            focusTarget={origin}
            path={entry.path}
          />
        </>
      )}
    </TreeItem>
  );
}

function workingTree(data: readonly WorkspaceTreeChange[] | undefined) {
  const changes = new Map<string, WorkspaceTreeChange>();
  const changedFolders = new Set<string>();
  for (const change of data ?? []) {
    changes.set(change.path, change);
    for (const path of [change.path, change.previousPath]) {
      if (!path) continue;
      const parts = path.split("/");
      for (let depth = 1; depth < parts.length; depth++)
        changedFolders.add(parts.slice(0, depth).join("/"));
    }
  }
  return { changes, changedFolders };
}

export function FileTree({
  files,
  locale,
  t,
}: {
  files: CapturedWorkspaceFiles;
  locale: string;
  t: Translate;
}) {
  const data = files.useChanges();
  const restoreFileFocus = useRef<(path: string) => boolean>(null);
  const source = useMemo(
    () => ({ files, t, restoreFileFocus, ...workingTree(data) }),
    [files, t, data],
  );
  return (
    <I18nProvider locale={locale}>
      <Source value={source}>
        <TreeViewport />
      </Source>
    </I18nProvider>
  );
}

type FileTreeState = Parameters<
  NonNullable<ComponentPropsWithRef<typeof Tree>["render"]>
>[1]["state"];

function hasFocusableFile(state: FileTreeState, path: string): boolean {
  // The collection includes virtualized rows and excludes collapsed descendants.
  return (
    !state.selectionManager.isDisabled(path) &&
    [...state.collection].some(
      (item) => item.type === "item" && item.key === path,
    )
  );
}

function TreeScrollPort({
  state,
  tree,
  ...props
}: ComponentPropsWithRef<"div"> & {
  state: FileTreeState;
  tree: RefObject<HTMLDivElement | null>;
}) {
  const { restoreFileFocus } = useTree();
  const visible = useContentVisible();
  const [returningPath, setReturningPath] = useState<string | null>(null);
  const parkingFocus = useRef(false);
  const { selectionManager } = state;
  useImperativeHandle(
    restoreFileFocus,
    () => (path) => {
      const viewport = tree.current;
      if (!visible || !viewport) return false;
      parkingFocus.current = true;
      viewport.focus({ preventScroll: true });
      parkingFocus.current = false;
      if (viewport.ownerDocument.activeElement !== viewport) return false;
      // React Aria can still render the previous collection in the return commit.
      setReturningPath(path);
      return true;
    },
    [tree, visible],
  );
  useLayoutEffect(() => {
    if (returningPath === null) return;
    const viewport = tree.current;
    if (
      !visible ||
      !viewport ||
      viewport.ownerDocument.activeElement !== viewport
    ) {
      setReturningPath(null);
      return;
    }
    if (hasFocusableFile(state, returningPath)) {
      if (!selectionManager.isFocused) selectionManager.setFocused(true);
      selectionManager.setFocusedKey(returningPath);
    }
  }, [returningPath, selectionManager, state, tree, visible]);

  return (
    <div
      {...props}
      onFocusCapture={(event) => {
        props.onFocusCapture?.(event);
        const { currentTarget: viewport, target } = event;
        if (target === viewport && parkingFocus.current) {
          selectionManager.setFocusedKey(null);
          selectionManager.setFocused(true);
        }
        if (
          returningPath === null ||
          target === viewport ||
          !viewport.contains(target)
        )
          return;
        setReturningPath(null);
        if (
          !(target instanceof HTMLElement) ||
          target.dataset.filePath !== returningPath
        )
          return;
        // React Aria mounts the focused key. Reveal its row inside this scrollport.
        const bounds = target.getBoundingClientRect();
        const top = viewport.getBoundingClientRect().top + viewport.clientTop;
        const bottom = top + viewport.clientHeight;
        if (bounds.top < top) viewport.scrollTop += bounds.top - top;
        else if (bounds.bottom > bottom)
          viewport.scrollTop += bounds.bottom - bottom;
      }}
      onBlurCapture={(event) => {
        props.onBlurCapture?.(event);
        if (!event.currentTarget.contains(event.relatedTarget))
          setReturningPath(null);
      }}
    />
  );
}

function TreeViewport() {
  const { files, t } = useTree();
  const directory = useDirectory("", true);
  const tree = useRef<HTMLDivElement>(null);
  const [menuPath, setMenuPath] = useState("");
  const [failure, setFailure] = useState<string>();
  const copy = useCopy(menuPath, t("copy"));
  const { lastFilePath, expandedDirs } = files.useNavigation();
  const expanded = useMemo(() => new Set<Key>(expandedDirs), [expandedDirs]);
  const onTreeKey = (event: KeyboardEvent<HTMLDivElement>) => {
    if (
      event.defaultPrevented ||
      event.altKey ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey ||
      isImeKey(event.nativeEvent) ||
      !["Enter", "ArrowLeft", "ArrowRight"].includes(event.key)
    )
      return;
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
    <ContextMenu>
      {failure && (
        <div role="alert" style={styles.statuses}>
          {failure}
          <Button
            onClick={(event) => {
              handoffFocus(event.currentTarget, tree.current);
              setFailure(undefined);
            }}
            variant="ghost"
          >
            {t("close")}
          </Button>
        </div>
      )}
      <ContextMenu.Trigger
        onKeyDownCapture={onTreeKey}
        style={{
          display: "flex",
          flex: "1 1 0",
          minHeight: 0,
          flexDirection: "column",
        }}
        onContextMenu={(event) => {
          const row =
            event.target instanceof Element
              ? event.target.closest<HTMLElement>("[data-file-path]")
              : null;
          if (!row?.dataset.filePath || !event.currentTarget.contains(row)) {
            event.preventBaseUIHandler();
            return;
          }
          setMenuPath(row.dataset.filePath);
        }}
      >
        <Virtualizer layout={FileTreeLayout} shouldObserveItemSize>
          <Tree
            ref={tree}
            render={(props, { state }) => (
              <TreeScrollPort {...props} state={state} tree={tree} />
            )}
            aria-label={t("title")}
            expandedKeys={expanded}
            onExpandedChange={(keys) =>
              files.setExpandedDirs([...keys].map(String))
            }
            selectionMode="none"
            renderEmptyState={() =>
              directory.isError ||
              directory.last?.coverage.budgetExhausted ? null : (
                <div
                  role="status"
                  style={{ paddingInline: layout.compactGutter }}
                >
                  {t(
                    directory.last && !directory.hasNextPage
                      ? "empty"
                      : "loading",
                  )}
                </div>
              )
            }
            style={styles.tree}
          >
            <Collection
              items={directory.entries}
              dependencies={[expanded, lastFilePath]}
            >
              {(entry) => (
                <Item
                  id={entry.path}
                  entry={entry}
                  expanded={expanded}
                  ancestorsExpanded
                  currentPath={lastFilePath}
                />
              )}
            </Collection>
            <DirectoryLoader directory={directory} />
          </Tree>
        </Virtualizer>
        <div style={styles.statuses}>
          <DirectoryFeedback directory={directory} focusTarget={tree} />
        </div>
      </ContextMenu.Trigger>
      <ContextMenu.Popover aria-label={menuPath}>
        <ContextMenu.Menu>
          <ContextMenu.Item onClick={() => void copy()}>
            <Icon glyph={Copy} />
            <Label>{t("copy")}</Label>
          </ContextMenu.Item>
          {files.reveal && (
            <ContextMenu.Item
              onClick={() =>
                void files
                  .reveal?.(menuPath)
                  .catch((error: unknown) =>
                    setFailure(failureText(error, t("revealFailed"))),
                  )
              }
            >
              <Icon glyph={FolderOpen} />
              <Label>{t("reveal")}</Label>
            </ContextMenu.Item>
          )}
        </ContextMenu.Menu>
      </ContextMenu.Popover>
    </ContextMenu>
  );
}
