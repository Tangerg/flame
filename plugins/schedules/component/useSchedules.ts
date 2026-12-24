import {
  useCallback,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  readConfiguredModelCatalog,
  type PluginCommandChange,
} from "@flame/runtime-client";
import {
  type CommandActivity,
  mutationSettlementIsUnknown,
  OperationFailure,
  scrollPositions,
  failureText as failure,
  type WorkbenchContext,
  useTranslator,
  contributionTopic,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import { type ModelInfo } from "@flame/runtime-client/wire";
import {
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { templates } from "./templates";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
import {
  type Schedule,
  type Draft,
  type Command,
  type Outcome,
  type Edit,
  type ModelRead,
  type ProjectRead,
} from "./types";
import {
  AUTHORING_LABELS,
  METHODS,
  isAuthoringMethod,
  type AuthoringMethod,
} from "./methods";
import { ScheduleCatalog } from "./scheduleCatalog";
import { bindScheduleOperations } from "./scheduleCommands";
export const enabled = (item: Schedule) => item.nextRunAt !== undefined;
export const modelKey = (provider: string, model: string) =>
  JSON.stringify([provider, model]);
export const selection = (model?: ModelInfo, reasoningEffort = "") => ({
  provider: model?.provider ?? "",
  model: model?.model ?? "",
  reasoningEffort,
});
// What the schedules backend refuses, by its codes.
const REVISION_CONFLICT = "revision";
const NOT_FOUND = "not_found";
const REFUSED_FIELDS: Readonly<Record<string, keyof Draft>> = {
  invalid_cron: "cron",
  invalid_time_zone: "timeZone",
  invalid_project: "projectId",
  workspace: "cwd",
  model: "modelSelection",
  model_input: "modelSelection",
};

// The unset project, model or reasoning choice.
export const DEFAULT_CHOICE = "default";

// "all" lifts the status filter; the others keep schedules in that state.
export const UNFILTERED = "all";
export const SCHEDULE_FILTERS = [UNFILTERED, "enabled", "disabled"] as const;
export type ScheduleFilter = (typeof SCHEDULE_FILTERS)[number];

type ScheduleTask =
  { kind: "edit"; edit: Edit } | { kind: "delete"; schedule: Schedule };

type RetainedTask = {
  task: ScheduleTask;
  idempotencyKey: string;
  label: string;
};

export function useScheduleTranslation(locale: string) {
  return useTranslator(CATALOGS, locale);
}

function scheduleOf(task: ScheduleTask): Schedule | undefined {
  return task.kind === "delete" ? task.schedule : task.edit.basis;
}

export function useSchedules(
  context: WorkbenchContext,
  locale: string,
  observation: CommandActivity<Command>,
  projectId?: string,
) {
  const t = useScheduleTranslation(locale);
  const dateTime = useMemo(
    () =>
      new Intl.DateTimeFormat(locale, {
        dateStyle: "medium",
        timeStyle: "short",
      }),
    [locale],
  );
  const operations = useMemo(() => bindScheduleOperations(context), [context]);
  const catalog = useMemo(
    () =>
      new ScheduleCatalog(
        (cursor, signal) =>
          operations.query(METHODS.list, { cursor, projectId }, signal),
        context.signal,
      ),
    [context.signal, operations, projectId],
  );
  const read = useSyncExternalStore(catalog.subscribe, catalog.snapshot);
  const { refresh, openPage } = catalog;
  const [projects, setProjects] = useState<ProjectRead>();
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<ScheduleFilter>(UNFILTERED);
  const modelSource = useMemo(
    () => ({
      runtime: context.runtime,
      track: context.track,
      signal: context.signal,
    }),
    [context.runtime, context.track, context.signal],
  );
  const [modelRead, setModelRead] = useState<ModelRead>();
  const [modelRefresh, setModelRefresh] = useState(0);
  const currentModels =
    modelRead?.source === modelSource ? modelRead : undefined;
  const models = [...(currentModels?.catalogs.values() ?? [])].flat();
  const [task, setTask] = useState<ScheduleTask>();
  const edit = task?.kind === "edit" ? task.edit : undefined;
  const deleteTarget = task?.kind === "delete" ? task.schedule : undefined;
  const retainedTask = useRef<RetainedTask>(undefined);
  const searchElement = useRef<HTMLInputElement>(null);
  const taskOpener = useRef<HTMLElement>(null);
  const titleElement = useRef<HTMLInputElement>(null);
  const deleteCancel = useRef<HTMLButtonElement>(null);
  const resolveOpener = useCallback(
    () =>
      taskOpener.current?.isConnected
        ? taskOpener.current
        : searchElement.current,
    [],
  );
  const command = useSyncExternalStore(
    observation.subscribe,
    observation.snapshot,
  );
  useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const original = context.signal.aborted
    ? undefined
    : operations.originalCommand();
  const pending = original?.state === "recoverable" ? original : undefined;
  const [outcome, setOutcome] = useState<Outcome>();
  const [liveError, setLiveError] = useState<string>();
  const pagePosition = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const control = read.accepted?.focusFrom;
    const active = control?.ownerDocument.activeElement;
    if (
      control &&
      (active === control || active === control.ownerDocument.body)
    )
      pagePosition.current?.focus();
  }, [read.accepted]);
  useEffect(() => {
    setLiveError(undefined);
    const stop = observeRuntimeSnapshot(
      context,
      { topics: [contributionTopic(context)] },
      () => void catalog.refresh(),
      (error) => setLiveError(failure(error)),
    );
    return () => {
      stop();
      catalog.stop();
    };
  }, [context, catalog]);
  useEffect(() => {
    const controller = new AbortController();
    const signal = AbortSignal.any([modelSource.signal, controller.signal]);
    setModelRead((previous) => ({
      source: modelSource,
      catalogs:
        previous?.source === modelSource ? previous.catalogs : new Map(),
      loading: true,
    }));
    const readModels = async () => {
      try {
        const { models, failures } = await readConfiguredModelCatalog(
          modelSource.runtime,
          signal,
        );
        if (signal.aborted) return;
        setModelRead((previous) => {
          const catalogs = Map.groupBy(models, (model) => model.provider);
          if (previous?.source === modelSource) {
            for (const { provider } of failures) {
              const retained = previous.catalogs.get(provider);
              if (retained) catalogs.set(provider, retained);
            }
          }
          const errors = failures.map(
            ({ provider, error }) => `${provider}: ${failure(error)}`,
          );
          return {
            source: modelSource,
            catalogs,
            loading: false,
            error: errors.join("; ") || undefined,
          };
        });
      } catch (error) {
        if (!signal.aborted)
          setModelRead((previous) => ({
            source: modelSource,
            catalogs:
              previous?.source === modelSource ? previous.catalogs : new Map(),
            loading: false,
            error: failure(error),
          }));
      }
    };
    void modelSource.track(() => readModels());
    return () => controller.abort();
  }, [modelSource, modelRefresh]);

  const choosesProject = edit !== undefined && projectId === undefined;
  useEffect(() => {
    if (!choosesProject) return;
    const controller = new AbortController();
    const signal = AbortSignal.any([context.signal, controller.signal]);
    void context.track(async () => {
      try {
        const items = await context.runtime.projects
          .list({ archived: false }, signal)
          .autoPagingToArray();
        if (!signal.aborted) setProjects({ items });
      } catch (error) {
        if (!signal.aborted)
          setProjects((previous) => ({
            items: previous?.items ?? [],
            error: failure(error),
          }));
      }
    });
    return () => controller.abort();
  }, [choosesProject, context]);

  function problem(
    code: string | undefined,
    fallback: string,
    owner?: ScheduleTask,
  ): Outcome {
    if (code === REVISION_CONFLICT)
      return { kind: "problem", text: t(`conflict.${owner?.kind ?? "row"}`) };
    if (code === NOT_FOUND)
      return { kind: "problem", text: t("refused.notFound") };
    const field = code && REFUSED_FIELDS[code];
    return field
      ? { kind: "problem", text: t(`refused.${field}`), field }
      : { kind: "problem", text: fallback };
  }

  // The dialog stays open on the revision it conflicted with, so confirming it
  // again is a decision about that revision.
  async function adoptLatest(owned: ScheduleTask) {
    await refresh();
    const id = scheduleOf(owned)?.id;
    const latest = catalog
      .snapshot()
      .accepted?.page.rows.find((row) => row.id === id);
    if (!latest || context.signal.aborted) return;
    setTask((current) => {
      if (!current || scheduleOf(current)?.id !== id) return current;
      return current.kind === "delete"
        ? { ...current, schedule: latest }
        : { ...current, edit: { ...current.edit, basis: latest } };
    });
  }

  const resolveTask = useEffectEvent((change: PluginCommandChange) => {
    const retained = retainedTask.current;
    if (
      change.type !== "resolved" ||
      retained?.idempotencyKey !== change.idempotencyKey
    )
      return;
    retainedTask.current = undefined;
    const { resolution } = change;
    if (task !== retained.task) return;
    if (resolution.type === "retired") {
      if (!observation.snapshot()) setOutcome(undefined);
      return;
    }
    if (resolution.type === "confirmed") completeTask(retained.task);
    if (observation.snapshot()) return;
    if (resolution.type === "confirmed") {
      setOutcome({
        kind: "completed",
        text: t("notice.completed", { label: retained.label }),
      });
      void refresh();
      return;
    }
    setOutcome(problem(resolution.code, t("notice.refused"), retained.task));
    void adoptLatest(retained.task);
  });
  useEffect(() => operations.subscribeCommands(resolveTask), [operations]);

  function observe(
    command: Command,
    execute: () => Promise<MethodOutputs[keyof MethodOutputs]> | undefined,
    owner?: ScheduleTask,
  ) {
    if (context.signal.aborted) return;
    void observation.run(command, async () => {
      try {
        const attempt = execute();
        if (!attempt) return;
        if (!command.recovering) setOutcome(undefined);
        const output = await attempt;
        if (context.signal.aborted) return;
        if (owner) completeTask(owner);
        setOutcome(
          "runId" in output
            ? { kind: "started", sessionId: output.sessionId }
            : {
                kind: "completed",
                text: t("notice.completed", { label: command.label }),
              },
        );
        void refresh();
      } catch (error) {
        if (context.signal.aborted) return;
        const code = error instanceof OperationFailure ? error.code : undefined;
        setOutcome(problem(code, failure(error), owner));
        const unresolved = mutationSettlementIsUnknown(error);
        if (unresolved && owner) {
          const original = operations.originalCommand();
          if (
            original?.state === "recoverable" &&
            original.method === command.method
          ) {
            retainedTask.current = {
              idempotencyKey: original.idempotencyKey,
              task: owner,
              label: command.label,
            };
          }
        }
        if (unresolved) return;
        if (owner) void adoptLatest(owner);
        else void refresh();
      }
    });
  }
  function submit<K extends AuthoringMethod>(
    method: K,
    input: MethodInputs[K],
    command: Omit<Command, "method">,
    owner?: ScheduleTask,
  ) {
    observe(
      { ...command, method },
      () => operations.submit(method, input),
      owner,
    );
  }
  function reconcile(key: string) {
    if (context.signal.aborted) return;
    const original = operations.originalCommand();
    if (original?.state !== "recoverable" || original.idempotencyKey !== key)
      return;
    const { method } = original;
    if (!isAuthoringMethod(method)) return;
    const retained = retainedTask.current;
    observe(
      { method, label: t(AUTHORING_LABELS[method]), recovering: true },
      () => original.recover(),
      retained?.idempotencyKey === key ? retained.task : undefined,
    );
  }
  function beginTask(opener: HTMLElement, next: ScheduleTask) {
    if (busy) return;
    taskOpener.current = opener;
    setOutcome(undefined);
    retainedTask.current = undefined;
    setTask(next);
  }
  function closeTask(owned: ScheduleTask) {
    if (owned !== task) return;
    if (retainedTask.current?.task === owned) retainedTask.current = undefined;
    setTask((current) => (current === owned ? undefined : current));
  }
  function completeTask(owned: ScheduleTask) {
    // A deleted row takes its menu with it.
    if (owned.kind === "delete") taskOpener.current = searchElement.current;
    closeTask(owned);
  }
  function add(opener: HTMLElement, template?: (typeof templates)[number]) {
    const canUseCurrentFolder =
      projectId === undefined || context.project?.id === projectId;
    beginTask(opener, {
      kind: "edit",
      edit: {
        draft: {
          title: template ? t(`template.${template.id}.title`) : "",
          instructions: template
            ? t(`template.${template.id}.instructions`)
            : "",
          cron: template?.cron ?? "",
          timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
          cwd: canUseCurrentFolder ? (context.workspace?.hostPath ?? "") : "",
          projectId: projectId ?? context.project?.id,
          modelSelection: selection(),
          enabled: true,
        },
      },
    });
  }
  function editSchedule(item: Schedule, opener: HTMLElement) {
    beginTask(opener, {
      kind: "edit",
      edit: {
        basis: structuredClone(item),
        draft: {
          title: item.title,
          instructions: item.instructions,
          cron: item.cron,
          timeZone: item.timeZone,
          cwd: item.cwd,
          projectId: item.projectId,
          modelSelection: structuredClone(item.modelSelection),
          enabled: enabled(item),
        },
      },
    });
  }
  function confirmDeletion(item: Schedule, opener: HTMLElement) {
    beginTask(opener, { kind: "delete", schedule: structuredClone(item) });
  }
  function deleteConfirmed() {
    if (task?.kind === "delete") {
      const { id, revision } = task.schedule;
      submit(
        METHODS.delete,
        { id, expectedRevision: revision },
        { label: t("command.delete") },
        task,
      );
    }
  }
  function runNow(item: Schedule) {
    submit(
      METHODS.runNow,
      { id: item.id },
      {
        label: t("command.runNow"),
        row: { id: item.id, progress: t("progress.runNow") },
      },
    );
  }
  function toggleEnabled(item: Schedule) {
    const next = !enabled(item);
    submit(
      METHODS.update,
      {
        id: item.id,
        expectedRevision: item.revision,
        enabled: next,
      },
      {
        label: t(next ? "command.enable" : "command.disable"),
        row: {
          id: item.id,
          progress: t(next ? "progress.enable" : "progress.disable"),
        },
      },
    );
  }
  function patch<K extends keyof Draft>(key: K, value: Draft[K]) {
    if (outcome?.kind === "problem" && outcome.field === key)
      setOutcome(undefined);
    setTask((current) =>
      current?.kind === "edit"
        ? {
            ...current,
            edit: {
              ...current.edit,
              draft: { ...current.edit.draft, [key]: value },
            },
          }
        : current,
    );
  }
  function save() {
    if (task?.kind !== "edit" || !canSave) return;
    const { edit } = task;
    const draft = {
      ...edit.draft,
      title: edit.draft.title.trim(),
      instructions: edit.draft.instructions.trim(),
      cron: edit.draft.cron.trim(),
      timeZone: edit.draft.timeZone.trim(),
      projectId: edit.draft.projectId?.trim(),
    };
    if (edit.basis)
      submit(
        METHODS.update,
        {
          id: edit.basis.id,
          expectedRevision: edit.basis.revision,
          title: draft.title,
          instructions: draft.instructions,
          cron: draft.cron,
          timeZone: draft.timeZone,
          cwd: draft.cwd,
          projectId: draft.projectId ?? "",
          enabled: draft.enabled,
          modelSelection: draft.modelSelection,
        },
        { label: t("command.save") },
        task,
      );
    else submit(METHODS.create, draft, { label: t("command.create") }, task);
  }
  function cancelTask() {
    if (command || !task) return;
    if (!pending) setOutcome(undefined);
    closeTask(task);
  }
  function filterPage(nextSearch: string, nextStatus: ScheduleFilter = status) {
    if (nextSearch === search && nextStatus === status) return;
    setSearch(nextSearch);
    setStatus(nextStatus);
    for (const position of scrollPositions(searchElement.current))
      position.element.scrollTop = 0;
  }
  const page = read.accepted?.page;
  const rows = page?.rows ?? [];
  const matching = rows.filter(
    (item) =>
      (status === UNFILTERED ||
        (enabled(item) ? "enabled" : "disabled") === status) &&
      `${item.id} ${item.title} ${item.instructions} ${item.cron} ${item.cwd}`
        .toLocaleLowerCase()
        .includes(search.toLocaleLowerCase()),
  );
  const busy = command !== undefined || original !== undefined;
  const canSave = Boolean(
    !busy &&
    edit?.draft.instructions.trim() &&
    edit.draft.cron.trim() &&
    edit.draft.timeZone.trim(),
  );
  const selectedModel = models.find(
    (model) =>
      model.provider === edit?.draft.modelSelection.provider &&
      model.model === edit?.draft.modelSelection.model,
  );
  const selectedKey =
    edit?.draft.modelSelection.provider && edit.draft.modelSelection.model
      ? modelKey(
          edit.draft.modelSelection.provider,
          edit.draft.modelSelection.model,
        )
      : DEFAULT_CHOICE;
  return {
    t,
    choosesProject,
    projects,
    currentProject: context.project,
    dateTime,
    outcome,
    command,
    pending,
    reconcile,
    searchElement,
    search,
    filterPage,
    add,
    status,
    read,
    busy,
    refresh,
    openPage,
    pagePosition,
    liveError,
    edit,
    titleElement,
    resolveOpener,
    cancelTask,
    save,
    canSave,
    patch,
    selectedKey,
    models,
    selectedModel,
    currentModels,
    setModelRefresh,
    deleteTarget,
    deleteCancel,
    page,
    rows,
    matching,
    editSchedule,
    confirmDeletion,
    deleteConfirmed,
    runNow,
    toggleEnabled,
  };
}

export type ScheduleState = ReturnType<typeof useSchedules>;
export type Translate = ScheduleState["t"];
