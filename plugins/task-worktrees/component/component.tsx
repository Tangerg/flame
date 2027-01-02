import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  defineComponent,
  failureText,
  ResultCheck,
  SnapshotStatus,
  type ComponentSource,
  type PluginComponentProps,
  type Translate,
  useRuntimeSnapshot,
  useTranslator,
} from "@flame/component-sdk";
import { Plus } from "@flame/icons/react";
import {
  Button,
  DialogPresence,
  Icon,
  Notice,
  useFocusReturn,
} from "@flame/ui";
import { distinctPathSuffixes } from "@flame/ui/distinct-names";
import {
  isErrorType,
  type TaskTree,
  type Workspace,
} from "@flame/runtime-client";
import type { Handoff } from "@flame/runtime-client/wire";
import {
  type CommandStatus,
  NoGitCheckout,
  TaskWorktreeCommands,
  type TaskWorktreeMutation,
} from "./commands";
import { CreateWorktree, type DraftRefusal, ReleaseWorktree } from "./dialogs";
import type { HandoffPosition } from "./useHandoff";
import {
  type ScopeOption,
  WorktreeControls,
  WorktreeList,
} from "./WorktreeList";
import { type Staging, type Visit, WorktreePage } from "./WorktreePage";
import {
  readWorktrees,
  type WorktreeCatalog,
  type WorktreeContext,
  worktreeTitle,
} from "./worktrees";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const catalogs = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

const ALL_REPOSITORIES = "";
const CURRENT_REPOSITORY = "current";
const NEW_DRAFT = { base: "HEAD", setup: "" };

interface Bookmark {
  id: string;
  scope: string;
  position?: HandoffPosition;
}

type View =
  | { kind: "list" }
  | { kind: "creating" }
  | (Visit & {
      kind: "worktree";
      outcome?: "staged" | "stale";
      releasing?: { name: string; version: TaskTree["version"] };
    });

interface Reading {
  scope: string;
  result: WorktreeCatalog;
}

export const TaskWorktrees = defineComponent<unknown, unknown, WorktreeContext>(
  (source) => {
    const bookmarks = captureBookmarks(source);
    return (props) => <TaskWorktreeView {...props} bookmarks={bookmarks} />;
  },
);

/** Where the reader has left each Session and workspace. */
function captureBookmarks({ signal }: ComponentSource) {
  const bookmarks = new Map<string, Bookmark>();
  signal.addEventListener("abort", () => bookmarks.clear(), { once: true });
  return {
    of: (place: string) => bookmarks.get(place),
    keep(place: string, bookmark: Bookmark | undefined) {
      if (signal.aborted) return;
      if (bookmark) {
        bookmarks.set(place, bookmark);
      } else {
        bookmarks.delete(place);
      }
    },
  };
}

function TaskWorktreeView({
  context,
  locale,
  bookmarks,
}: PluginComponentProps<unknown, unknown, WorktreeContext> & {
  bookmarks: ReturnType<typeof captureBookmarks>;
}) {
  const { signal, sessionId, workspace } = context;
  const place = JSON.stringify([sessionId, workspace.workspaceId]);
  const remember = useCallback(
    (bookmark: Bookmark | undefined) => {
      if (!signal.aborted) bookmarks.keep(place, bookmark);
    },
    [place, signal, bookmarks],
  );
  return (
    <TaskWorktreePane
      key={place}
      context={context}
      locale={locale}
      bookmark={bookmarks.of(place)}
      remember={remember}
    />
  );
}

const isStale = (error: unknown) =>
  isErrorType(error, "workspace_changed") ||
  isErrorType(error, "version_conflict") ||
  isErrorType(error, "preview_changed") ||
  isErrorType(error, "preview_expired");

type Failure = Extract<CommandStatus, { phase: "failed" }>;

/** Why no worktree was created, as far as the reader can change it. */
function draftRefusal(
  { operation, error }: Failure,
  t: Translate,
): DraftRefusal | undefined {
  if (operation !== "create") return undefined;
  if (error instanceof NoGitCheckout || isErrorType(error, "vcs_unavailable")) {
    return { source: t("notRepository") };
  }
  if (isErrorType(error, "invalid_params")) return { base: t("baseUnknown") };
  if (isErrorType(error, "launch_forbidden")) {
    return { setup: t("setupForbidden") };
  }
  return undefined;
}

/** What the reader can do about a refusal the page knows. */
function knownProblem(failure: Failure, t: Translate): string | undefined {
  const { operation, error } = failure;
  if (operation === "apply") {
    if (isStale(error)) return t("previewStale");
    if (isErrorType(error, "task_not_ready")) return t("applyBusy");
  }
  if (operation === "release") {
    if (isErrorType(error, "task_in_use")) return t("releaseInUse");
    if (isErrorType(error, "workspace_changed")) return t("releaseMoved");
  }
  const refusal = draftRefusal(failure, t);
  return refusal && Object.values(refusal)[0];
}

function TaskWorktreePane({
  context,
  locale,
  bookmark,
  remember,
}: PluginComponentProps<unknown, unknown, WorktreeContext> & {
  bookmark: Bookmark | undefined;
  remember(bookmark: Bookmark | undefined): void;
}) {
  const { runtime, signal, workspace } = context;
  const t = useTranslator(catalogs, locale);
  const commands = useMemo(() => new TaskWorktreeCommands(context), [context]);
  const command = useSyncExternalStore(commands.subscribe, commands.snapshot);
  const [scope, setScope] = useState(bookmark?.scope ?? CURRENT_REPOSITORY);
  const reading = useRuntimeSnapshot<Reading>(
    context,
    [{ name: "tasks" }],
    async (active) => {
      const filter =
        scope === CURRENT_REPOSITORY
          ? undefined
          : scope === ALL_REPOSITORIES
            ? "all"
            : { sourceId: scope };
      const result = await readWorktrees(
        runtime,
        { workspaceId: workspace.workspaceId, filter },
        active,
      );
      return { scope, result };
    },
    { refreshOn: scope },
  );
  const [view, setView] = useState<View>(
    bookmark
      ? { kind: "worktree", id: bookmark.id, resume: bookmark.position }
      : { kind: "list" },
  );
  const [draft, setDraft] = useState<{
    source?: string;
    base: string;
    setup: string;
  }>(NEW_DRAFT);
  const shownView = useRef(view);
  useLayoutEffect(() => {
    shownView.current = view;
  }, [view]);
  const viewport = useRef<HTMLDivElement>(null);
  const [row, setRow] = useState<HTMLButtonElement | null>(null);
  const createButton = useRef<HTMLButtonElement>(null);
  const releaseFocus = useFocusReturn();
  const known = reading.value;
  const home = known?.result.current;
  const worktrees = known?.scope === scope ? known.result.items : undefined;
  const page = view.kind === "worktree" ? view : undefined;
  const openedId = page?.id;
  const resume = page?.resume;
  const opened = worktrees?.find(({ task }) => task.id === openedId);
  useEffect(() => {
    commands.restorePending();
  }, [commands]);

  const position = useCallback(
    (next: HandoffPosition | undefined) =>
      remember(openedId ? { id: openedId, scope, position: next } : undefined),
    [remember, openedId, scope],
  );

  useEffect(() => position(resume), [position, resume]);

  const show = (next: View) => {
    commands.dismiss();
    setView(next);
  };

  const closeDialog = () =>
    show(page ? { ...page, releasing: undefined } : { kind: "list" });

  // The worktree a command answers with can belong to a repository that the
  // list is not showing.
  const reveal = ({ id, sourceId }: TaskTree, outcome?: "staged") => {
    const shown = scope === CURRENT_REPOSITORY ? home?.id : scope;
    if (shown !== ALL_REPOSITORIES && shown !== sourceId) {
      setScope(sourceId === home?.id ? CURRENT_REPOSITORY : sourceId);
    }
    show({ kind: "worktree", id, outcome });
  };

  const sources = known?.result.sources ?? [];
  const pathOf = ({ root }: Workspace) => root.hostPath ?? root.label;
  const labels = distinctPathSuffixes(sources.map(pathOf));
  const labelOf = (value: Workspace) => labels.get(pathOf(value)) ?? value.name;
  const others = sources.filter(({ id }) => id !== home?.id);
  const scopes: ScopeOption[] = others.length
    ? [
        {
          value: CURRENT_REPOSITORY,
          label: home ? labelOf(home) : t("currentSource"),
        },
        ...others.map((value) => ({ value: value.id, label: labelOf(value) })),
        { value: ALL_REPOSITORIES, label: t("allWorktrees") },
      ]
    : [];

  const inWorkspace =
    scope === CURRENT_REPOSITORY || scope === ALL_REPOSITORIES;
  const sourceId = inWorkspace ? (home?.id ?? workspace.workspaceId) : scope;
  const source =
    draft.source ??
    sources.find(({ id }) => id === sourceId)?.root.hostPath ??
    (inWorkspace ? workspace.hostPath : "");
  const create = async () => {
    const task = await commands.create({
      source:
        draft.source === undefined
          ? { workspaceId: sourceId }
          : { path: draft.source.trim() },
      base: draft.base.trim(),
      setup: draft.setup.trim() ? draft.setup : undefined,
    });
    if (!task || signal.aborted) return;
    setDraft(NEW_DRAFT);
    // Setup can outlast the dialog. Its worktree opens only for a waiting reader.
    if (shownView.current.kind === "creating") reveal(task);
  };

  const stage = async ({ preview, digest }: Handoff) => {
    const task = await commands.apply({ preview, digest });
    if (signal.aborted) return;
    const settled = commands.snapshot();
    if (task) {
      reveal(task, "staged");
    } else if (page && settled.phase === "failed" && isStale(settled.error)) {
      show({ ...page, outcome: "stale" });
    }
  };

  const release = async () => {
    if (!page?.releasing || releaseChanged) return;
    const released = await commands.release({
      taskId: page.id,
      version: page.releasing.version,
    });
    if (released && !signal.aborted) show({ kind: "list" });
  };

  const recover = async () => {
    if (command.phase !== "unconfirmed") return;
    const { operation } = command;
    const task = await commands.recover();
    if (!task || signal.aborted) return;
    if (operation === "release") {
      show({ kind: "list" });
    } else {
      reveal(task, operation === "apply" ? "staged" : undefined);
    }
  };

  const locked = command.phase === "sending" || command.phase === "unconfirmed";
  const releaseChanged =
    page?.releasing &&
    (opened?.task.version !== page.releasing.version ||
      (command.phase === "failed" &&
        isErrorType(command.error, "version_conflict")));
  const pending = (operation: TaskWorktreeMutation) =>
    command.phase === "sending" && command.operation === operation;
  const staging: Staging =
    page?.outcome ??
    (pending("apply") ? "sending" : locked ? "locked" : "idle");
  const refusal =
    view.kind === "creating" && command.phase === "failed"
      ? draftRefusal(command, t)
      : undefined;
  const feedback = !refusal && (
    <CommandFeedback t={t} command={command} onRecover={() => void recover()} />
  );

  const createAction = (
    <Button
      ref={createButton}
      variant="primary"
      onClick={() => show({ kind: "creating" })}
    >
      <Icon glyph={Plus} size="sm" /> {t("create")}
    </Button>
  );
  const empty = worktrees?.length === 0 && scopes.length === 0;

  return (
    <>
      <WorktreePage
        t={t}
        locale={locale}
        context={context}
        scope={scope}
        viewportRef={viewport}
        visit={page && { ...page, row: row ?? undefined }}
        worktree={opened}
        missing={
          !!worktrees &&
          !opened &&
          !reading.loading &&
          reading.error === undefined
        }
        remember={position}
        reload={reading.reload}
        reloading={reading.loading}
        staging={staging}
        feedback={
          <>
            {view.kind !== "creating" && !page?.releasing && feedback}
            <SnapshotStatus
              snapshot={{ ...reading, value: worktrees }}
              failed={t("read.failed")}
              t={t}
            />
          </>
        }
        controls={
          !empty &&
          (known || reading.error !== undefined) && (
            <WorktreeControls
              t={t}
              scope={scope}
              scopes={scopes}
              onScope={setScope}
              create={createAction}
            />
          )
        }
        onStage={(handoff) => void stage(handoff)}
        onRestart={() => {
          if (page) show({ ...page, outcome: undefined });
        }}
        onRelease={(opener) => {
          if (!page || !opened) return;
          releaseFocus.openedFrom(opener, row ?? opener);
          show({
            ...page,
            releasing: {
              name: worktreeTitle(opened, t),
              version: opened.task.version,
            },
          });
        }}
        onClose={() => show({ kind: "list" })}
      >
        {worktrees && (
          <WorktreeList
            t={t}
            locale={locale}
            worktrees={worktrees}
            emptyReason={
              scope === CURRENT_REPOSITORY && !home
                ? t("noCurrentRepository")
                : undefined
            }
            create={empty && createAction}
            selected={openedId}
            selectedRow={setRow}
            onOpen={(worktree) =>
              show({
                kind: "worktree",
                id: worktree.task.id,
                name: worktreeTitle(worktree, t),
              })
            }
          />
        )}
      </WorktreePage>
      <DialogPresence>
        {view.kind === "creating" && (
          <CreateWorktree
            t={t}
            draft={{ ...draft, source }}
            onChange={(change) => {
              commands.dismiss();
              setDraft((current) => ({ ...current, ...change }));
            }}
            creating={pending("create")}
            locked={locked}
            feedback={feedback}
            refusal={refusal}
            finalFocus={() =>
              shownView.current.kind === "worktree"
                ? viewport.current
                : createButton.current
            }
            onSubmit={() => void create()}
            onClose={closeDialog}
          />
        )}
        {page?.releasing && (
          <ReleaseWorktree
            t={t}
            name={page.releasing.name}
            releasing={pending("release")}
            locked={locked}
            invalidated={
              !locked &&
              releaseChanged &&
              t(opened ? "releaseChanged" : "about.released")
            }
            feedback={feedback}
            finalFocus={() =>
              releaseFocus.finalFocus() ||
              viewport.current ||
              createButton.current
            }
            onConfirm={() => void release()}
            onClose={closeDialog}
          />
        )}
      </DialogPresence>
    </>
  );
}

function CommandFeedback({
  t,
  command,
  onRecover,
}: {
  t: Translate;
  command: CommandStatus;
  onRecover(): void;
}) {
  if (command.phase === "unconfirmed") {
    return (
      <ResultCheck
        t={t}
        error={command.error}
        checking={command.checking}
        check={onRecover}
      />
    );
  }
  if (command.phase === "sending" && command.operation === "create") {
    return <Notice>{t("creating")}</Notice>;
  }
  if (command.phase !== "failed") return null;
  const known = knownProblem(command, t);
  return (
    <Notice status="danger" title={known === undefined && t("failed")}>
      {known ?? failureText(command.error, t)}
    </Notice>
  );
}
