import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  failureText,
  type PluginComponentProps,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  isImeKey,
  Metadata,
  Panel,
  PanelTitle,
  RecordBody,
  RecordGroup,
  Select,
  TextArea,
  TextField,
} from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import {
  isErrorType,
  type TaskWorktree,
  type WorktreeHandoff,
} from "@flame/runtime-client";
import { TaskWorktreeCommands, type TaskWorktreeMutation } from "./commands";
import { HandoffBack, HandoffReview } from "./HandoffReview";
import { readHandoffFiles, type HandoffFile } from "./handoffFiles";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const catalogs = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

type Preview =
  | { phase: "loading"; task: TaskWorktree }
  | { phase: "ready"; handoff: WorktreeHandoff; files: HandoffFile[] }
  | { phase: "failed"; task: TaskWorktree; message: string };

type Opening = { phase: "opening" } | { phase: "failed"; error: unknown };

const ALL_WORKTREES = "";

export function TaskWorktrees({ context, locale }: PluginComponentProps) {
  const { runtime, signal, track } = context;
  const worktrees = runtime.workspaces.tasks;
  const commands = useMemo(() => new TaskWorktreeCommands(context), [context]);
  const command = useSyncExternalStore(commands.subscribe, commands.snapshot);
  const t = useTranslator(catalogs, locale);
  const [source, setSource] = useState<string>();
  const [base, setBase] = useState("HEAD");
  const [setup, setSetup] = useState("");
  const [catalog, setCatalog] = useContextState<{
    tasks?: TaskWorktree[];
    checkoutRoot?: string;
    checkoutError?: unknown;
    error?: unknown;
  }>(context);
  const [sourceFilter, setSourceFilter] = useContextState<string>(context);
  const [previewState, setPreview] = useContextState<Preview>(context);
  const [opening, setOpening] = useContextState<Opening>(context);
  const previewTrigger = useRef<HTMLButtonElement>(null);
  const previewHeading = useRef<HTMLHeadingElement>(null);
  const presenting = previewState !== undefined;
  const workspacePath = context.workspace?.ref.path;
  const location = source ?? workspacePath ?? "";
  const tasks = catalog?.tasks;
  const checkoutRoot = catalog?.checkoutRoot;
  const currentSource = checkoutRoot
    ? (tasks?.find((task) => task.workspace.path === checkoutRoot)?.source
        .path ?? checkoutRoot)
    : undefined;
  const scope = sourceFilter ?? currentSource ?? ALL_WORKTREES;
  const sources = new Set(tasks?.map((task) => task.source.path));
  if (currentSource) sources.add(currentSource);
  if (scope) sources.add(scope);
  const scopeOptions = [
    { value: ALL_WORKTREES, label: t("allWorktrees") },
    ...Array.from(workspaceLabels([...sources].sort()), ([path, name]) => ({
      value: path,
      label: path === currentSource ? t("currentSource", { name }) : name,
      title: path,
    })),
  ];
  const visibleTasks = scope
    ? tasks?.filter((task) => task.source.path === scope)
    : tasks;
  const commandError =
    command.phase === "failed" || command.phase === "unconfirmed"
      ? command.error
      : undefined;

  useLayoutEffect(() => {
    if (presenting) previewHeading.current?.focus();
    else if (previewTrigger.current) {
      previewTrigger.current.focus();
      previewTrigger.current = null;
    }
  }, [presenting]);

  useEffect(() => {
    commands.restorePending();
  }, [commands]);

  useEffect(() => {
    const stop = new AbortController();
    const observing = AbortSignal.any([signal, stop.signal]);
    let previousRead: AbortController | undefined;
    const refresh = () => {
      previousRead?.abort();
      const read = new AbortController();
      previousRead = read;
      const reading = AbortSignal.any([observing, read.signal]);
      void track(async () => {
        const [listed, checkout] = await Promise.allSettled([
          worktrees.list(reading),
          workspacePath
            ? runtime.workspace({ path: workspacePath }).checkout.get(reading)
            : Promise.resolve(undefined),
        ]);
        if (reading.aborted) return;
        if (listed.status === "rejected") throw listed.reason;
        setCatalog((previous) => ({
          tasks: listed.value.data,
          checkoutRoot:
            checkout.status === "fulfilled"
              ? checkout.value?.checkout?.root
              : previous?.checkoutRoot,
          checkoutError:
            checkout.status === "rejected" ? checkout.reason : undefined,
        }));
      }).catch((error: unknown) => {
        if (!reading.aborted)
          setCatalog((previous) => ({ ...previous, error }));
      });
    };
    void track(() =>
      watchRuntimeTopics(
        runtime,
        { topics: ["taskWorktrees.changed"] },
        observing,
        refresh,
      ),
    ).catch((error: unknown) => {
      if (!observing.aborted)
        setCatalog((previous) => ({ ...previous, error }));
    });
    return () => stop.abort();
  }, [runtime, worktrees, workspacePath, signal, track, setCatalog]);

  const showPreview = async (task: TaskWorktree) => {
    commands.clearFailure();
    setPreview({ phase: "loading", task });
    previewHeading.current?.focus();
    let handoff: WorktreeHandoff;
    try {
      handoff = await track((reading) => worktrees.preview(task.id, reading));
    } catch (error) {
      setPreview({
        phase: "failed",
        task,
        message: failureText(error, t("failed")),
      });
      return;
    }
    if (signal.aborted) return;
    try {
      setPreview({
        phase: "ready",
        handoff,
        files: readHandoffFiles(handoff.patch),
      });
    } catch {
      setPreview({ phase: "failed", task, message: t("previewUnreadable") });
    }
  };

  const closePreview = () => {
    commands.clearFailure();
    setPreview(undefined);
  };

  const settle = async (
    operation: TaskWorktreeMutation,
    submit: () => Promise<boolean>,
    submittedSetup?: string,
  ) => {
    const committed = await submit();
    if (signal.aborted) return;
    if (!committed) {
      const current = commands.snapshot();
      if (
        operation === "apply" &&
        current.phase === "failed" &&
        isErrorType(current.error, "revision_conflict")
      ) {
        setPreview((previous) =>
          previous?.phase === "ready"
            ? {
                phase: "failed",
                task: previous.handoff.worktree,
                message: t("previewStale"),
              }
            : previous,
        );
        previewHeading.current?.focus();
      }
      return;
    }
    if (operation === "apply") setPreview(undefined);
    else if (submittedSetup !== undefined)
      setSetup((current) => (current === submittedSetup ? "" : current));
  };

  const open = async (task: TaskWorktree) => {
    if (!context.openSession) return;
    setOpening({ phase: "opening" });
    try {
      const workspace = { path: task.workspace.path };
      const projectId = context.project?.id;
      const {
        data: [found],
      } = await track((reading) =>
        runtime.sessions.list({ workspace, limit: 1 }, reading),
      );
      const session =
        found ??
        (await track((creating) =>
          runtime.sessions.create({ workspace, projectId }, creating),
        ));
      if (signal.aborted) return;
      await context.openSession(session.id);
      setOpening(undefined);
    } catch (error) {
      setOpening({ phase: "failed", error });
    }
  };

  const busy =
    command.phase === "sending" ||
    previewState?.phase === "loading" ||
    opening?.phase === "opening";
  const disabled = busy || command.phase === "unconfirmed";
  const recovery = command.phase === "unconfirmed" && (
    <Button
      disabled={busy}
      onClick={() => void settle(command.operation, () => commands.recover())}
    >
      {t("recover")}
    </Button>
  );
  const error =
    commandError ?? (opening?.phase === "failed" ? opening.error : undefined);

  const worktreeCatalog = (
    <Panel label={t("title")} header={<PanelTitle>{t("title")}</PanelTitle>}>
      {error !== undefined && (
        <p role="alert">{failureText(error, t("failed"))}</p>
      )}
      {catalog?.error !== undefined && (
        <p role="alert">{failureText(catalog.error, t("failed"))}</p>
      )}
      {command.phase === "committed" && command.operation === "apply" && (
        <p role="status">{t("applied")}</p>
      )}
      {command.phase === "committed" && command.operation === "create" && (
        <p role="status">{t("created")}</p>
      )}
      {recovery}
      <FormField label={t("scope")}>
        <Select
          label={t("scope")}
          value={scope}
          onValueChange={setSourceFilter}
          options={scopeOptions}
          disabled={tasks === undefined}
        />
      </FormField>
      {catalog?.checkoutError !== undefined && (
        <Metadata role="status">{t("checkoutScopeFailed")}</Metadata>
      )}
      <Disclosure title={t("create")} indicator="trailing">
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (disabled || !location.trim() || !base.trim()) return;
            void settle(
              "create",
              () =>
                commands.create({
                  source: { path: location.trim() },
                  base: base.trim(),
                  setup: setup.trim() ? setup : undefined,
                }),
              setup,
            );
          }}
        >
          <FormField label={t("source")}>
            <TextField
              value={location}
              onChange={(event) => setSource(event.target.value)}
            />
          </FormField>
          <FormField label={t("base")}>
            <TextField
              value={base}
              onChange={(event) => setBase(event.target.value)}
            />
          </FormField>
          <FormField label={t("setup")}>
            <TextArea
              value={setup}
              onChange={(event) => setSetup(event.target.value)}
            />
          </FormField>
          <FormActions label={t("create")}>
            <Button
              type="submit"
              variant="primary"
              disabled={disabled || !location.trim() || !base.trim()}
            >
              {t("create")}
            </Button>
          </FormActions>
        </form>
      </Disclosure>
      {visibleTasks === undefined && catalog?.error === undefined && (
        <Metadata role="status">{t("worktreesLoading")}</Metadata>
      )}
      {visibleTasks?.length === 0 && catalog?.error === undefined && (
        <Metadata role="status">
          {t(scope ? "emptySource" : "emptyRuntime")}
        </Metadata>
      )}
      {visibleTasks?.map((task) => (
        <RecordGroup key={task.id}>
          <RecordBody>
            <bdi dir="ltr">
              <code>{task.workspace.path}</code>
            </bdi>
          </RecordBody>
          <Metadata>
            {t("sourceCheckout")}{" "}
            <bdi dir="ltr">
              <code style={{ overflowWrap: "anywhere" }}>
                {task.source.path}
              </code>
            </bdi>
          </Metadata>
          <Metadata>
            <code>{task.base}</code>
          </Metadata>
          {task.setup && (
            <details>
              <summary>
                {t("setup")}
                {task.setup.exitCode === undefined
                  ? ""
                  : ` · ${task.setup.exitCode}`}
              </summary>
              <pre className="whitespace-pre-wrap break-all">
                {task.setup.command}
                {"\n"}
                {task.setup.output}
              </pre>
            </details>
          )}
          <FormActions label={t("title")}>
            <Button
              disabled={disabled || !task.available || !context.openSession}
              onClick={() => void open(task)}
            >
              {t("open")}
            </Button>
            <Button
              disabled={disabled || !task.available}
              onClick={(event) => {
                previewTrigger.current = event.currentTarget;
                void showPreview(task);
              }}
            >
              {t("preview")}
            </Button>
            <Button
              disabled={disabled}
              onClick={() =>
                void settle("release", () => commands.release(task.id))
              }
            >
              {t("release")}
            </Button>
          </FormActions>
        </RecordGroup>
      ))}
    </Panel>
  );

  return (
    <>
      <div hidden={presenting}>{worktreeCatalog}</div>
      {previewState && (
        <Panel
          label={t("preview")}
          onKeyDown={(event) => {
            if (
              busy ||
              event.defaultPrevented ||
              event.key !== "Escape" ||
              isImeKey(event.nativeEvent)
            )
              return;
            event.preventDefault();
            event.stopPropagation();
            closePreview();
          }}
          header={
            <PanelTitle ref={previewHeading} tabIndex={-1}>
              {t("preview")}
            </PanelTitle>
          }
        >
          {previewState.phase === "ready" ? (
            <HandoffReview
              t={t}
              handoff={previewState.handoff}
              files={previewState.files}
              onClose={closePreview}
              onApply={() =>
                void settle("apply", () =>
                  commands.apply({
                    id: previewState.handoff.worktree.id,
                    digest: previewState.handoff.digest,
                  }),
                )
              }
              applyDisabled={disabled}
              applying={command.phase === "sending"}
              recovery={command.phase === "unconfirmed" ? recovery : undefined}
              failure={
                commandError === undefined
                  ? undefined
                  : failureText(commandError, t("failed"))
              }
            />
          ) : (
            <>
              <HandoffBack
                label={t("title")}
                onBack={closePreview}
                disabled={busy}
              />
              {previewState.phase === "loading" ? (
                <Metadata role="status">{t("previewLoading")}</Metadata>
              ) : (
                <>
                  <Metadata role="alert">{previewState.message}</Metadata>
                  <FormActions label={t("preview")}>
                    <Button
                      onClick={() => void showPreview(previewState.task)}
                      disabled={disabled}
                    >
                      {t("previewRefresh")}
                    </Button>
                  </FormActions>
                </>
              )}
            </>
          )}
        </Panel>
      )}
    </>
  );
}
