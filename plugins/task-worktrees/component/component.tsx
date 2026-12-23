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
  type PluginComponentProps,
  type Translate,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import { Alert, Button, Metadata, useContentVisible } from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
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
import { CreateWorktree, ReleaseWorktree } from "./dialogs";
import type { HandoffPosition } from "./useHandoff";
import { type ScopeOption, WorktreeList } from "./WorktreeList";
import { type Staging, WorktreePage } from "./WorktreePage";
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
  | {
      kind: "worktree";
      id: string;
      /** Where a reader who comes back to the pane left this page. */
      resume?: HandoffPosition;
      /** What became of the changes the reader staged from this page. */
      outcome?: "staged" | "stale";
      releasing?: boolean;
    };

interface Reading {
  scope: string;
  result?: WorktreeCatalog;
  /** The repository the current workspace belongs to, once read. */
  home?: Workspace;
  error?: unknown;
}

export const TaskWorktrees = defineComponent<unknown, unknown, WorktreeContext>(
  (source) => {
    const bookmarks = new Map<string, Bookmark>();
    source.signal.addEventListener("abort", () => bookmarks.clear(), {
      once: true,
    });
    return function TaskWorktreeView(props) {
      const { context } = props;
      const place = JSON.stringify([
        context.sessionId,
        context.workspace.workspaceId,
      ]);
      const { signal } = context;
      const remember = useCallback(
        (bookmark: Bookmark | undefined) => {
          if (source.signal.aborted || signal.aborted) return;
          if (bookmark) bookmarks.set(place, bookmark);
          else bookmarks.delete(place);
        },
        [place, signal],
      );
      return (
        <TaskWorktreePane
          key={place}
          {...props}
          bookmark={bookmarks.get(place)}
          remember={remember}
        />
      );
    };
  },
);

const isStale = (error: unknown) =>
  isErrorType(error, "workspace_changed") ||
  isErrorType(error, "version_conflict") ||
  isErrorType(error, "preview_changed") ||
  isErrorType(error, "preview_expired");

function problemOf(
  { operation, error }: Extract<CommandStatus, { phase: "failed" }>,
  t: Translate,
): string {
  if (operation === "create") {
    if (error instanceof NoGitCheckout || isErrorType(error, "vcs_unavailable"))
      return t("notRepository");
    if (isErrorType(error, "invalid_params")) return t("baseUnknown");
    if (isErrorType(error, "launch_forbidden")) return t("setupForbidden");
  }
  if (operation === "apply") {
    if (isStale(error)) return t("previewStale");
    if (isErrorType(error, "task_not_ready")) return t("applyBusy");
  }
  if (operation === "release") {
    if (isErrorType(error, "task_in_use")) return t("releaseInUse");
    if (isErrorType(error, "workspace_changed")) return t("releaseMoved");
  }
  return failureText(error, t("failed"));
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
  const { runtime, signal, track, workspace } = context;
  const visible = useContentVisible();
  const t = useTranslator(catalogs, locale);
  const commands = useMemo(() => new TaskWorktreeCommands(context), [context]);
  const command = useSyncExternalStore(commands.subscribe, commands.snapshot);
  const [scope, setScope] = useState(bookmark?.scope ?? CURRENT_REPOSITORY);
  const [reading, setReading] = useContextState<Reading>(context);
  const [attempt, setAttempt] = useState(0);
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
  const list = useRef<HTMLDivElement>(null);
  const createForm = useRef<HTMLFormElement>(null);
  const createButton = useRef<HTMLButtonElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const releaseButton = useRef<HTMLElement>(null);
  const nextFocus = useRef<"page" | "create" | { row: string }>(undefined);

  const home = reading?.home;
  const matching = reading?.scope === scope ? reading : undefined;
  const worktrees = matching?.result?.items;
  const page = view.kind === "worktree" ? view : undefined;
  const openedId = page?.id;
  const resume = page?.resume;
  const opened = worktrees?.find(({ task }) => task.id === openedId);
  const presenting = opened !== undefined;

  useLayoutEffect(() => {
    const target = nextFocus.current;
    if (!target || presenting !== (target === "page")) return;
    nextFocus.current = undefined;
    if (target === "page") {
      heading.current?.focus({ preventScroll: true });
      return;
    }
    const row =
      target !== "create" &&
      Array.from(
        list.current?.querySelectorAll<HTMLButtonElement>("[data-worktree]") ??
          [],
      ).find((button) => button.dataset.worktree === target.row);
    (row || createButton.current)?.focus();
  }, [presenting, view]);

  useEffect(() => {
    commands.restorePending();
  }, [commands]);

  const position = useCallback(
    (next: HandoffPosition | undefined) =>
      remember(openedId ? { id: openedId, scope, position: next } : undefined),
    [remember, openedId, scope],
  );

  useEffect(() => position(resume), [position, resume]);

  useEffect(() => {
    if (!visible) return;
    const request =
      scope === CURRENT_REPOSITORY
        ? { workspaceId: workspace.workspaceId }
        : { sourceId: scope || undefined };
    const stop = new AbortController();
    const observing = AbortSignal.any([signal, stop.signal]);
    let previousRead: AbortController | undefined;
    const fail = (error: unknown) =>
      setReading((previous) => ({
        scope,
        home: previous?.home,
        result: previous?.scope === scope ? previous.result : undefined,
        error,
      }));
    const refresh = () => {
      previousRead?.abort();
      const read = new AbortController();
      previousRead = read;
      const active = AbortSignal.any([observing, read.signal]);
      void track(async () => {
        const result = await readWorktrees(runtime, request, active);
        if (active.aborted) return;
        setReading((previous) => ({
          scope,
          result,
          home: scope === CURRENT_REPOSITORY ? result.current : previous?.home,
        }));
      }).catch((error: unknown) => {
        if (!active.aborted) fail(error);
      });
    };
    void track(() =>
      watchRuntimeTopics(
        runtime,
        { topics: [{ name: "tasks" }] },
        observing,
        refresh,
      ),
    ).catch((error: unknown) => {
      if (!observing.aborted) fail(error);
    });
    return () => stop.abort();
  }, [attempt, visible, runtime, scope, workspace, signal, track, setReading]);

  const show = (next: View, focus: typeof nextFocus.current) => {
    commands.dismiss();
    nextFocus.current = focus;
    setView(next);
  };

  // A dialog also reports closing as a newer view replaces it. Keep that view.
  const closeDialog = () => {
    commands.dismiss();
    setView((shown) => {
      if (shown.kind === "creating") return { kind: "list" };
      return shown.kind === "worktree" && shown.releasing
        ? { ...shown, releasing: false }
        : shown;
    });
  };

  // The worktree a command answers with can belong to a repository that the
  // list is not showing.
  const reveal = ({ id, sourceId }: TaskTree, outcome?: "staged") => {
    const shown = scope === CURRENT_REPOSITORY ? home?.id : scope;
    if (shown !== ALL_REPOSITORIES && shown !== sourceId)
      setScope(sourceId === home?.id ? CURRENT_REPOSITORY : sourceId);
    show({ kind: "worktree", id, outcome }, "page");
  };

  const sources = reading?.result?.sources ?? [];
  const pathOf = ({ root }: Workspace) => root.hostPath ?? root.label;
  const labels = workspaceLabels(sources.map(pathOf));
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

  const shownSource = sources.find(({ id }) => id === scope) ?? home;
  const source =
    draft.source ?? shownSource?.root.hostPath ?? workspace.hostPath;
  const create = async () => {
    const task = await commands.create({
      source:
        draft.source === undefined
          ? { workspaceId: shownSource?.id ?? workspace.workspaceId }
          : { path: draft.source.trim() },
      base: draft.base.trim(),
      setup: draft.setup.trim() ? draft.setup : undefined,
    });
    if (!task || signal.aborted) return;
    setDraft(NEW_DRAFT);
    // Setup can outlast the dialog. Its worktree opens only for a waiting reader.
    if (createForm.current) reveal(task);
  };

  const stage = async ({ preview, digest }: Handoff) => {
    const task = await commands.apply({ preview, digest });
    if (signal.aborted) return;
    const settled = commands.snapshot();
    if (task) reveal(task, "staged");
    else if (page && settled.phase === "failed" && isStale(settled.error))
      show({ ...page, outcome: "stale" }, "page");
  };

  const release = async ({ id: taskId, version }: TaskTree) => {
    const released = await commands.release({ taskId, version });
    if (released && !signal.aborted) show({ kind: "list" }, "create");
  };

  const recover = async () => {
    if (command.phase !== "unconfirmed") return;
    const { operation } = command;
    const task = await commands.recover();
    if (!task || signal.aborted) return;
    if (operation === "release") show({ kind: "list" }, "create");
    else reveal(task, operation === "apply" ? "staged" : undefined);
  };

  const locked = command.phase === "sending" || command.phase === "unconfirmed";
  const pending = (operation: TaskWorktreeMutation) =>
    command.phase === "sending" && command.operation === operation;
  const staging: Staging =
    page?.outcome ??
    (pending("apply") ? "sending" : locked ? "locked" : "idle");
  const feedback = (
    <CommandFeedback t={t} command={command} onRecover={() => void recover()} />
  );

  return (
    <>
      <div hidden={presenting} ref={list}>
        <WorktreeList
          t={t}
          locale={locale}
          worktrees={worktrees}
          problem={
            matching?.error === undefined
              ? undefined
              : failureText(matching.error, t("failed"))
          }
          onRetry={() => setAttempt((count) => count + 1)}
          emptyReason={
            scope === CURRENT_REPOSITORY && !home
              ? t("noCurrentRepository")
              : undefined
          }
          scope={scope}
          scopes={scopes}
          onScope={setScope}
          feedback={
            view.kind === "creating" ? undefined : pending("create") ? (
              <Metadata role="status">{t("creating")}</Metadata>
            ) : (
              feedback
            )
          }
          createButton={createButton}
          onCreate={() => {
            commands.dismiss();
            setView({ kind: "creating" });
          }}
          onOpen={(id) => show({ kind: "worktree", id }, "page")}
        />
      </div>
      {page && opened && (
        <WorktreePage
          key={opened.task.id}
          t={t}
          context={context}
          worktree={opened}
          resume={resume}
          remember={position}
          heading={heading}
          staging={staging}
          feedback={page.releasing ? undefined : feedback}
          onStage={(handoff) => void stage(handoff)}
          onRestart={() => {
            commands.dismiss();
            setView({ ...page, outcome: undefined });
          }}
          onRelease={(opener) => {
            commands.dismiss();
            releaseButton.current = opener;
            setView({ ...page, releasing: true });
          }}
          onClose={() => show({ kind: "list" }, { row: opened.task.id })}
        />
      )}
      {view.kind === "creating" && (
        <CreateWorktree
          ref={createForm}
          t={t}
          draft={{ ...draft, source }}
          onChange={(change) =>
            setDraft((current) => ({ ...current, ...change }))
          }
          creating={pending("create")}
          locked={locked}
          feedback={feedback}
          finalFocus={createButton}
          onSubmit={() => void create()}
          onClose={closeDialog}
        />
      )}
      {page?.releasing && opened && (
        <ReleaseWorktree
          t={t}
          name={worktreeTitle(opened, t)}
          releasing={pending("release")}
          locked={locked}
          feedback={feedback}
          finalFocus={releaseButton}
          onConfirm={() => void release(opened.task)}
          onClose={closeDialog}
        />
      )}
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
  if (command.phase === "unconfirmed")
    return (
      <Alert status="warning">
        <Alert.Indicator />
        <Alert.Content>
          <Alert.Title>{t("unconfirmed")}</Alert.Title>
          {command.error !== undefined && (
            <Alert.Description>
              {failureText(command.error, t("failed"))}
            </Alert.Description>
          )}
        </Alert.Content>
        <Button variant="tertiary" size="sm" onClick={onRecover}>
          {t("recover")}
        </Button>
      </Alert>
    );
  if (command.phase === "failed")
    return (
      <Alert status="danger">
        <Alert.Indicator />
        <Alert.Content>
          <Alert.Description>{problemOf(command, t)}</Alert.Description>
        </Alert.Content>
      </Alert>
    );
  return null;
}
