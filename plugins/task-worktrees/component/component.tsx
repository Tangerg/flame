import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import {
  failureText,
  type PluginComponentProps,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import {
  Button,
  FormActions,
  FormField,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  RecordBody,
  RecordGroup,
  TextArea,
  TextField,
} from "@flame/ui";
import type { TaskWorktree, WorktreeHandoff } from "@flame/runtime-client";
import { TaskWorktreeCommands, type TaskWorktreeMutation } from "./commands";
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
  | { phase: "loading" }
  | { phase: "ready"; handoff: WorktreeHandoff }
  | { phase: "failed"; error: unknown };

type Opening = { phase: "opening" } | { phase: "failed"; error: unknown };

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
    error?: unknown;
  }>(context);
  const [previewState, setPreview] = useContextState<Preview>(context);
  const [opening, setOpening] = useContextState<Opening>(context);
  const location = source ?? context.workspace?.ref.path ?? "";
  const preview =
    previewState?.phase === "ready" ? previewState.handoff : undefined;
  const error =
    command.phase === "failed" ||
    (command.phase === "unconfirmed" && command.error !== undefined)
      ? command.error
      : previewState?.phase === "failed"
        ? previewState.error
        : opening?.phase === "failed"
          ? opening.error
          : undefined;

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
      void track(() => worktrees.list(reading)).then(
        ({ data }) => {
          if (!reading.aborted) setCatalog({ tasks: data });
        },
        (error: unknown) => {
          if (!reading.aborted)
            setCatalog((previous) => ({ ...previous, error }));
        },
      );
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
  }, [runtime, worktrees, signal, track, setCatalog]);

  const showPreview = async (id: string) => {
    setPreview({ phase: "loading" });
    try {
      const handoff = await track((reading) => worktrees.preview(id, reading));
      setPreview({ phase: "ready", handoff });
    } catch (error) {
      setPreview({ phase: "failed", error });
    }
  };

  const settle = async (
    operation: TaskWorktreeMutation,
    submit: () => Promise<boolean>,
    submittedSetup?: string,
  ) => {
    if (!(await submit()) || signal.aborted) return;
    if (operation !== "create") setPreview(undefined);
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

  return (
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
      {command.phase === "unconfirmed" && (
        <Button
          disabled={busy}
          onClick={() =>
            void settle(command.operation, () => commands.recover())
          }
        >
          {t("recover")}
        </Button>
      )}
      <PanelSection title={t("create")}>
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
      </PanelSection>
      <PanelSection title={t("title")}>
        {catalog?.tasks?.map((task) => (
          <RecordGroup key={task.id}>
            <RecordBody>
              <code className="break-all">{task.workspace.path}</code>
            </RecordBody>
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
                onClick={() => void showPreview(task.id)}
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
      </PanelSection>
      {preview && (
        <PanelSection title={t("preview")}>
          <Metadata>
            <code>
              {preview.branch ?? t("detachedHead")} · {preview.head}
            </code>
          </Metadata>
          <RecordBody>
            <code className="break-all">{preview.worktree.source.path}</code>
          </RecordBody>
          <pre className="whitespace-pre-wrap break-words">{preview.patch}</pre>
          <FormActions label={t("preview")}>
            <Button
              variant="primary"
              disabled={disabled || !preview.patch}
              onClick={() =>
                void settle("apply", () =>
                  commands.apply({
                    id: preview.worktree.id,
                    digest: preview.digest,
                  }),
                )
              }
            >
              {t("apply")}
            </Button>
            <Button disabled={busy} onClick={() => setPreview(undefined)}>
              {t("cancel")}
            </Button>
          </FormActions>
        </PanelSection>
      )}
    </Panel>
  );
}
