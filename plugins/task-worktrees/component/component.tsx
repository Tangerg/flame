import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { Ellipsis } from "@flame/icons/react";
import {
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
  isImeKey,
  ListRow,
  Metadata,
  Panel,
  PanelHeader,
  PanelTitle,
  RecordGroup,
  Select,
  TextArea,
  Input,
  ListBox,
} from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import {
  isErrorType,
  type TaskWorktree,
  type TaskWorktreeCatalog,
  type TaskWorktreeCatalogRequest,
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
const CURRENT_REPOSITORY = "current";

export function TaskWorktrees({ context, locale }: PluginComponentProps) {
  const { runtime, signal, track } = context;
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
  const [previewState, setPreview] = useContextState<Preview>(context);
  const [opening, setOpening] = useContextState<Opening>(context);
  const previewTrigger = useRef<HTMLButtonElement>(null);
  const previewHeading = useRef<HTMLHeadingElement>(null);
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
              <Select.Trigger aria-label={t("scope")}>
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
                  label={t("taskActions")}
                  disabled={disabled}
                  previewLabel={t("preview")}
                  previewDisabled={!task.available}
                  onPreview={(opener) => {
                    previewTrigger.current = opener;
                    void showPreview(task);
                  }}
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
                      variant="ghost"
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

function TaskMenu({
  label,
  disabled,
  previewLabel,
  previewDisabled,
  onPreview,
  releaseLabel,
  onRelease,
}: {
  label: string;
  disabled: boolean;
  previewLabel: string;
  previewDisabled: boolean;
  onPreview(opener: HTMLButtonElement): void;
  releaseLabel: string;
  onRelease(): void;
}) {
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <Dropdown>
      <Button
        ref={trigger}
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
          <Dropdown.Item
            disabled={previewDisabled}
            onClick={() => onPreview(trigger.current!)}
          >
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
