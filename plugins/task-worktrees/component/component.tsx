import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { Ellipsis } from "@flame/icons/react";
import {
  defineComponent,
  failureText,
  type PluginComponentProps,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import {
  Button,
  Dropdown,
  Icon,
  Disclosure,
  Facts,
  FormActions,
  FormField,
  ListRow,
  Metadata,
  Panel,
  PanelHeader,
  RecordGroup,
  Select,
  TextArea,
  Input,
  ListBox,
  useContentVisible,
} from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import {
  isErrorType,
  type TaskWorktree,
  type TaskWorktreeCatalog,
  type TaskWorktreeCatalogRequest,
} from "@flame/runtime-client";
import { TaskWorktreeCommands, type TaskWorktreeMutation } from "./commands";
import {
  HandoffReview,
  type HandoffBookmark,
  type HandoffPreview,
  type HandoffReading,
} from "./HandoffReview";
import { readHandoffFiles } from "./handoffFiles";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const catalogs = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

type Opening = { phase: "opening" } | { phase: "failed"; error: unknown };

const ALL_WORKTREES = "";
const CURRENT_REPOSITORY = "current";

export const TaskWorktrees = defineComponent((source) => {
  const bookmarks = new Map<string, HandoffBookmark>();
  source.signal.addEventListener("abort", () => bookmarks.clear(), {
    once: true,
  });
  return function TaskWorktreeView(props) {
    const { context } = props;
    const scope = JSON.stringify([
      context.sessionId,
      context.workspace?.ref.path,
    ]);
    const { signal } = context;
    const remember = useCallback(
      (bookmark: HandoffBookmark | undefined) => {
        if (source.signal.aborted || signal.aborted) return;
        if (bookmark) bookmarks.set(scope, bookmark);
        else bookmarks.delete(scope);
      },
      [scope, signal],
    );
    return (
      <TaskWorktreePane
        key={scope}
        {...props}
        bookmark={bookmarks.get(scope)}
        remember={remember}
      />
    );
  };
});

function TaskWorktreePane({
  context,
  locale,
  bookmark,
  remember,
}: PluginComponentProps & {
  bookmark: HandoffBookmark | undefined;
  remember(bookmark: HandoffBookmark | undefined): void;
}) {
  const { runtime, signal, track } = context;
  const visible = useContentVisible();
  const worktrees = runtime.workspaces.tasks;
  const commands = useMemo(() => new TaskWorktreeCommands(context), [context]);
  const command = useSyncExternalStore(commands.subscribe, commands.snapshot);
  const t = useTranslator(catalogs, locale);
  const [source, setSource] = useState<string>();
  const [base, setBase] = useState("HEAD");
  const [setup, setSetup] = useState("");
  const [catalog, setCatalog] = useContextState<
    | { key: string; result: TaskWorktreeCatalog; error?: never }
    | { key: string; result?: never; error: unknown }
  >(context);
  const [sourceFilter, setSourceFilter] = useContextState<string>(context);
  const [previewState, setPreview] = useState<HandoffPreview | undefined>(() =>
    bookmark
      ? { phase: "loading", id: bookmark.id, resume: bookmark }
      : undefined,
  );
  const [opening, setOpening] = useContextState<Opening>(context);
  const catalogPane = useRef<HTMLDivElement>(null);
  const catalogScope = useRef<HTMLButtonElement>(null);
  const previewTrigger = useRef<string>(undefined);
  const previewHeading = useRef<HTMLHeadingElement>(null);
  const focusPreview = useRef(false);
  const pendingPreview =
    previewState?.phase === "loading" ? previewState : undefined;
  const presenting = previewState !== undefined;
  const workspacePath = context.workspace?.ref.path;
  const location = source ?? workspacePath ?? "";
  const scopedWorkspace =
    sourceFilter === undefined || sourceFilter === CURRENT_REPOSITORY
      ? workspacePath
      : undefined;
  const scopedSource =
    sourceFilter && sourceFilter !== CURRENT_REPOSITORY
      ? sourceFilter
      : undefined;
  const request = useMemo<TaskWorktreeCatalogRequest>(() => {
    if (scopedWorkspace) return { workspace: { path: scopedWorkspace } };
    if (scopedSource) return { source: { path: scopedSource } };
    return {};
  }, [scopedWorkspace, scopedSource]);
  const requestKey = scopedWorkspace
    ? `workspace:${scopedWorkspace}`
    : scopedSource
      ? `source:${scopedSource}`
      : ALL_WORKTREES;
  const matchingCatalog = catalog?.key === requestKey ? catalog : undefined;
  const tasks = matchingCatalog?.result?.tasks;
  const currentSource = scopedWorkspace
    ? matchingCatalog?.result?.source?.path
    : undefined;
  const scope = scopedWorkspace
    ? CURRENT_REPOSITORY
    : (scopedSource ?? ALL_WORKTREES);
  const sources = new Set(catalog?.result?.sources.map(({ path }) => path));
  if (currentSource) sources.add(currentSource);
  if (scopedSource) sources.add(scopedSource);
  const sourceLabels = workspaceLabels([...sources].sort());
  const scopeOptions = [
    ...(workspacePath
      ? [
          {
            value: CURRENT_REPOSITORY,
            label: t("currentSource"),
            detail: currentSource ? sourceLabels.get(currentSource) : undefined,
            title: currentSource,
          },
        ]
      : []),
    { value: ALL_WORKTREES, label: t("allWorktrees") },
    ...[...sourceLabels]
      .filter(([path]) => path !== currentSource)
      .map(([path, name]) => ({ value: path, label: name, title: path })),
  ];
  const emptyMessage =
    scopedWorkspace && !currentSource
      ? "noCurrentRepository"
      : scope
        ? "emptySource"
        : "emptyRuntime";
  const commandError =
    command.phase === "failed" || command.phase === "unconfirmed"
      ? command.error
      : undefined;

  useLayoutEffect(() => {
    if (presenting && focusPreview.current) {
      previewHeading.current?.focus({ preventScroll: true });
      focusPreview.current = false;
    } else if (!presenting && previewTrigger.current) {
      const opener = Array.from(
        catalogPane.current?.querySelectorAll<HTMLButtonElement>(
          "[data-worktree-actions]",
        ) ?? [],
      ).find(
        (button) => button.dataset.worktreeActions === previewTrigger.current,
      );
      (opener ?? catalogScope.current)?.focus();
      previewTrigger.current = undefined;
    }
  }, [presenting, pendingPreview]);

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
        const result = await worktrees.list(request, reading);
        if (!reading.aborted) setCatalog({ key: requestKey, result });
      }).catch((error: unknown) => {
        if (!reading.aborted) setCatalog({ key: requestKey, error });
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
      if (!observing.aborted) setCatalog({ key: requestKey, error });
    });
    return () => stop.abort();
  }, [runtime, worktrees, request, requestKey, signal, track, setCatalog]);

  useEffect(() => {
    if (!pendingPreview || !visible) return;
    const { id, resume } = pendingPreview;
    const controller = new AbortController();
    const reading = AbortSignal.any([controller.signal, signal]);
    const rejectPreview = (message: string) => {
      if (reading.aborted) return;
      remember(undefined);
      setPreview({ phase: "failed", id, message });
    };

    void track(() => worktrees.preview(id, reading)).then(
      (handoff) => {
        if (reading.aborted) return;
        if (resume && resume.digest !== handoff.digest) {
          rejectPreview(t("previewStale"));
          return;
        }
        let files;
        try {
          files = readHandoffFiles(handoff.patch);
        } catch {
          rejectPreview(t("previewUnreadable"));
          return;
        }
        const position: HandoffReading = resume?.reading ?? {
          layout: "unified",
          top: 0,
        };
        remember({ id, digest: handoff.digest, reading: position });
        setPreview({ phase: "ready", handoff, files, reading: position });
      },
      (error: unknown) => rejectPreview(failureText(error, t("failed"))),
    );
    return () => controller.abort();
  }, [pendingPreview, remember, signal, t, track, visible, worktrees]);

  const showPreview = (id: string) => {
    commands.clearFailure();
    focusPreview.current = true;
    setPreview({ phase: "loading", id });
  };

  const closePreview = () => {
    if (previewState)
      previewTrigger.current =
        previewState.phase === "ready"
          ? previewState.handoff.worktree.id
          : previewState.id;
    commands.clearFailure();
    remember(undefined);
    setPreview(undefined);
  };

  const readHandoff = (reading: HandoffReading) => {
    if (signal.aborted || previewState?.phase !== "ready") return;
    remember({
      id: previewState.handoff.worktree.id,
      digest: previewState.handoff.digest,
      reading,
    });
    if (
      reading.path !== previewState.reading.path ||
      reading.layout !== previewState.reading.layout
    ) {
      setPreview({ ...previewState, reading });
    }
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
        isErrorType(current.error, "version_conflict")
      ) {
        remember(undefined);
        setPreview((previous) =>
          previous?.phase === "ready"
            ? {
                phase: "failed",
                id: previous.handoff.worktree.id,
                message: t("previewStale"),
              }
            : previous,
        );
        previewHeading.current?.focus();
      }
      return;
    }
    if (operation === "apply") closePreview();
    else if (submittedSetup !== undefined)
      setSetup((current) => (current === submittedSetup ? "" : current));
  };

  const open = async (task: TaskWorktree) => {
    if (!context.openSession) return;
    setOpening({ phase: "opening" });
    try {
      const { id: workspaceId } = await track((reading) =>
        runtime.workspaces.resolve(
          { kind: "hostPath", path: task.workspace.path },
          reading,
        ),
      );
      const projectId = context.project?.id;
      const {
        items: [found],
      } = await track((reading) =>
        runtime.sessions.list({ workspaceId, limit: 1 }, reading),
      );
      const session =
        found ??
        (await track((creating) =>
          runtime.sessions.create({ workspaceId, projectId }, creating),
        ));
      if (signal.aborted) return;
      await context.openSession(session.session.id);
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
      variant="ghost"
    >
      {t("recover")}
    </Button>
  );
  const error =
    commandError ?? (opening?.phase === "failed" ? opening.error : undefined);

  const worktreeCatalog = (
    <Panel
      label={t("title")}
      header={<PanelHeader title={t("title")} />}
      controls={
        <search aria-label={t("scope")}>
          <FormField label={t("scope")}>
            <Select
              value={scope}
              onValueChange={(value) =>
                value !== null && setSourceFilter(value)
              }
              items={scopeOptions}
            >
              <Select.Trigger ref={catalogScope} aria-label={t("scope")}>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {(option) => (
                    <ListBox.Item
                      id={option.value}
                      textValue={option.label}
                      disabled={option.disabled}
                    >
                      {option.label}
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  )}
                </ListBox>
              </Select.Popover>
            </Select>
          </FormField>
        </search>
      }
    >
      {error !== undefined && (
        <p role="alert">{failureText(error, t("failed"))}</p>
      )}
      {matchingCatalog?.error !== undefined && (
        <p role="alert">{failureText(matchingCatalog.error, t("failed"))}</p>
      )}
      {command.phase === "committed" && command.operation === "apply" && (
        <p role="status">{t("applied")}</p>
      )}
      {command.phase === "committed" && command.operation === "create" && (
        <p role="status">{t("created")}</p>
      )}
      {recovery}
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("create")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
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
                <Input
                  value={location}
                  onChange={(event) => setSource(event.target.value)}
                />
              </FormField>
              <FormField label={t("base")}>
                <Input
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
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      {tasks === undefined && matchingCatalog?.error === undefined && (
        <Metadata role="status">{t("worktreesLoading")}</Metadata>
      )}
      {tasks?.length === 0 && matchingCatalog?.error === undefined && (
        <Metadata role="status">{t(emptyMessage)}</Metadata>
      )}
      {tasks && tasks.length > 0 && (
        <RecordGroup variant="list" aria-label={t("title")}>
          {tasks.map((task) => (
            <ListRow key={task.id} aria-label={task.workspace.path}>
              <Facts
                values={[
                  [
                    t("sourceCheckout"),
                    <bdi dir="ltr">{task.source.path}</bdi>,
                  ],
                  [
                    t("taskCheckout"),
                    <bdi dir="ltr">{task.workspace.path}</bdi>,
                  ],
                  [
                    t("base"),
                    task.available ? undefined : (
                      <code dir="ltr">{task.base}</code>
                    ),
                  ],
                ]}
              />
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
              <FormActions label={t("taskActions")}>
                <Button
                  disabled={disabled || !task.available || !context.openSession}
                  onClick={() => void open(task)}
                  variant="tertiary"
                  size="sm"
                >
                  {t("open")}
                </Button>
                <TaskMenu
                  taskId={task.id}
                  label={t("taskActions")}
                  disabled={disabled}
                  previewLabel={t("preview")}
                  previewDisabled={!task.available}
                  onPreview={() => showPreview(task.id)}
                  releaseLabel={t("release")}
                  onRelease={() =>
                    void settle("release", () => commands.release(task.id))
                  }
                />
              </FormActions>
            </ListRow>
          ))}
        </RecordGroup>
      )}
    </Panel>
  );

  return (
    <>
      <div hidden={presenting} ref={catalogPane}>
        {worktreeCatalog}
      </div>
      {previewState && (
        <HandoffReview
          t={t}
          preview={previewState}
          heading={previewHeading}
          onClose={closePreview}
          onRefresh={showPreview}
          onApply={() => {
            if (previewState.phase !== "ready") return;
            const { handoff } = previewState;
            void settle("apply", () =>
              commands.apply({
                id: handoff.worktree.id,
                digest: handoff.digest,
              }),
            );
          }}
          onRead={readHandoff}
          busy={busy}
          disabled={disabled}
          applying={command.phase === "sending"}
          recovery={command.phase === "unconfirmed" ? recovery : undefined}
          failure={
            commandError === undefined || previewState.phase !== "ready"
              ? undefined
              : failureText(commandError, t("failed"))
          }
        />
      )}
    </>
  );
}

function TaskMenu({
  taskId,
  label,
  disabled,
  previewLabel,
  previewDisabled,
  onPreview,
  releaseLabel,
  onRelease,
}: {
  taskId: string;
  label: string;
  disabled: boolean;
  previewLabel: string;
  previewDisabled: boolean;
  onPreview(): void;
  releaseLabel: string;
  onRelease(): void;
}) {
  return (
    <Dropdown>
      <Button
        data-worktree-actions={taskId}
        aria-label={label}
        disabled={disabled}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={Ellipsis} />
      </Button>
      <Dropdown.Popover placement="bottom end" aria-label={label}>
        <Dropdown.Menu>
          <Dropdown.Item disabled={previewDisabled} onClick={onPreview}>
            {previewLabel}
          </Dropdown.Item>
          <Dropdown.Item variant="danger" onClick={onRelease}>
            {releaseLabel}
          </Dropdown.Item>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
