import {
  type ReactNode,
  type RefObject,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { codeLabels, failureText, type Translate } from "@flame/component-sdk";
import { Refresh } from "@flame/icons/react";
import {
  Button,
  CodeBlock,
  CodeWrapButton,
  DiffBody,
  DiffFileHeader,
  DiffFileList,
  DiffFilePath,
  diffFileRow,
  type DiffFileSummary,
  Facts,
  Icon,
  bequeathFocus,
  Metadata,
  Notice,
  PanelHeader,
  RecordPanel,
  RecordActions,
  PanelSection,
  RecordMeta,
  Select,
  Toolbar,
  Tooltip,
  useContentVisible,
  SkeletonList,
} from "@flame/ui";
import type { Handoff, Setup } from "@flame/runtime-client/wire";
import type { HandoffFile } from "./handoffFiles";
import {
  type HandoffPosition,
  type HandoffReading,
  useHandoff,
} from "./useHandoff";
import {
  conditionOf,
  CONDITION_TONE,
  repositoryName,
  type Worktree,
  type WorktreeContext,
  worktreeTitle,
} from "./worktrees";

export type Staging = "idle" | "sending" | "staged" | "stale" | "locked";

const CHANGE_WORD = {
  new: "fileAdded",
  deleted: "fileDeleted",
  "rename-pure": "fileRenamed",
  "rename-changed": "fileRenamed",
  change: "fileModified",
} as const;

function fileSummary(file: HandoffFile, t: Translate): DiffFileSummary {
  const binary = file.patches.some((patch) => patch.binary);
  const [patch, ...others] = file.patches;
  const type = (!others.length && patch?.type) || "change";
  return {
    path: file.path,
    status: type === "change" && !binary ? undefined : t(CHANGE_WORD[type]),
    added: file.patches.reduce((total, patch) => total + patch.added, 0),
    removed: file.patches.reduce((total, patch) => total + patch.removed, 0),
    binary,
    previous: file.previousPath
      ? { path: file.previousPath, label: t("renamedFrom") }
      : undefined,
  };
}

export interface Visit {
  id: string;
  row?: HTMLElement;
  name?: string;
  resume?: HandoffPosition;
}

interface PageActions {
  staging: Staging;
  onStage(handoff: Handoff): void;
  onRestart(): void;
  onRelease(opener: HTMLElement): void;
}

export function WorktreePage({
  t,
  context,
  visit,
  worktree,
  missing,
  remember,
  viewport,
  scope,
  controls,
  feedback,
  children,
  onClose,
  ...actions
}: PageActions & {
  t: Translate;
  context: WorktreeContext;
  visit?: Visit;
  worktree?: Worktree;
  missing: boolean;
  remember(position: HandoffPosition | undefined): void;
  viewport: RefObject<HTMLDivElement | null>;
  scope: string;
  controls: ReactNode;
  feedback: ReactNode;
  children: ReactNode;
  onClose(): void;
}) {
  const visible = useContentVisible();
  const changes = useHandoff({
    t,
    context,
    worktree,
    resume: visit?.resume,
    remember,
  });
  const { accepted } = changes;
  const reading = accepted?.reading;
  const file = accepted?.files.find((item) => item.path === reading?.path);
  const scrollKey = file ?? accepted?.handoff;
  const positioned = useRef<typeof scrollKey>(undefined);
  const fileHeading = useRef<HTMLHeadingElement>(null);
  const fileList = useRef<HTMLElement>(null);
  const pendingFocus = useRef<
    { target: "file" } | { target: "list"; path: string }
  >(undefined);

  useLayoutEffect(() => {
    const body = viewport.current;
    if (!reading) {
      positioned.current = undefined;
      pendingFocus.current = undefined;
      return;
    }
    if (!visible || !body?.clientHeight || positioned.current === scrollKey)
      return;
    positioned.current = scrollKey;
    const focus = pendingFocus.current;
    pendingFocus.current = undefined;
    if (focus?.target === "list" && fileList.current)
      diffFileRow(fileList.current, focus.path)?.focus();
    else {
      body.scrollTop = reading.top;
      if (focus?.target === "file")
        fileHeading.current?.focus({ preventScroll: true });
    }
  }, [visible, scrollKey, reading, viewport]);

  function back() {
    if (!file || !reading) return onClose();
    pendingFocus.current = { target: "list", path: file.path };
    changes.read({ layout: reading.layout, top: 0 });
  }

  return (
    <RecordPanel
      label={t("title")}
      header={<PanelHeader title={t("title")} />}
      controls={controls}
      view={scope}
      feedback={feedback}
      bodyViewportRef={viewport}
      bodyScrollKey={scrollKey}
      style={file ? { maxWidth: "none" } : undefined}
      onScrollCapture={(event) => {
        const body = viewport.current;
        if (visible && body?.clientHeight && event.target === body && reading)
          changes.read({ ...reading, top: body.scrollTop });
      }}
      opened={
        visit && {
          id: visit.id,
          row: visit.row,
          title:
            file?.path ??
            (worktree
              ? worktreeTitle(worktree, t)
              : (visit.name ?? t("unnamed", { id: visit.id.slice(0, 7) }))),
          heading: file && (
            <DiffFileHeader
              ref={fileHeading}
              compact
              file={fileSummary(file, t)}
            />
          ),
          view: file
            ? `file ${file.path}`
            : actions.staging === "staged" || actions.staging === "stale"
              ? actions.staging
              : undefined,
          backLabel: t(file ? "backToChanges" : "back"),
          backDisabled: actions.staging === "sending",
          onBack: back,
          children:
            file && reading ? (
              <PatchReader
                t={t}
                file={file}
                layout={reading.layout}
                onChange={(layout) =>
                  changes.read({
                    ...reading,
                    layout,
                    top: viewport.current?.scrollTop ?? reading.top,
                  })
                }
              />
            ) : worktree ? (
              <WorktreeDetails
                t={t}
                context={context}
                worktree={worktree}
                changes={changes}
                fileList={fileList}
                onOpen={(path) => {
                  if (!reading) return;
                  pendingFocus.current = { target: "file" };
                  changes.read({ path, layout: reading.layout, top: 0 });
                }}
                {...actions}
              />
            ) : (
              missing && <Notice>{t("about.released")}</Notice>
            ),
        }
      }
    >
      {children}
    </RecordPanel>
  );
}

function PatchReader({
  t,
  file,
  layout,
  onChange,
}: {
  t: Translate;
  file: HandoffFile;
  layout: HandoffReading["layout"];
  onChange(layout: HandoffReading["layout"]): void;
}) {
  return (
    <>
      {file.patches.some((patch) => patch.hasLines && !patch.binary) && (
        <RecordActions>
          <Select
            aria-label={t("layout")}
            value={layout}
            onValueChange={(value) =>
              onChange(value === "split" ? "split" : "unified")
            }
            options={[
              { value: "unified", label: t("unified") },
              { value: "split", label: t("split") },
            ]}
          />
          <CodeWrapButton
            labels={{ wrap: t("common.wrap"), unwrap: t("common.unwrap") }}
          />
        </RecordActions>
      )}
      <div>
        {file.previousPath && (
          <Metadata>
            {t("renamedFrom")} <DiffFilePath path={file.previousPath} />
          </Metadata>
        )}
        {file.patches.map((patch) =>
          patch.hasLines && !patch.binary ? (
            <DiffBody
              key={`${file.path}:${patch.type}`}
              patch={patch.source}
              layout={layout}
              label={file.path}
            />
          ) : (
            (patch.binary || !file.previousPath) && (
              <Metadata key={`${file.path}:${patch.type}`}>
                {t(patch.binary ? "binary" : "noTextChanges")}
              </Metadata>
            )
          ),
        )}
      </div>
    </>
  );
}

function WorktreeDetails({
  t,
  context,
  worktree,
  changes,
  staging,
  fileList,
  onOpen,
  onStage,
  onRestart,
  onRelease,
}: PageActions & {
  t: Translate;
  context: WorktreeContext;
  worktree: Worktree;
  changes: ReturnType<typeof useHandoff>;
  fileList: RefObject<HTMLElement | null>;
  onOpen(path: string): void;
}) {
  const { task, location } = worktree;
  const session = useTaskSession(context, worktree);
  const { accepted } = changes;
  const refresh = () => {
    onRestart();
    changes.refresh();
  };
  return (
    <>
      {task.available && session && (
        <RecordActions>
          <Button
            variant="tertiary"
            isPending={session.opening}
            onClick={() => void session.open()}
          >
            {t(worktree.session ? "common.openSession" : "start")}
          </Button>
        </RecordActions>
      )}
      {session?.error !== undefined && (
        <Notice status="danger" title={t("sessionFailed")}>
          {failureText(session.error, t)}
        </Notice>
      )}
      {task.available ? (
        <PanelSection
          title={t("changes")}
          description={
            accepted &&
            staging !== "staged" &&
            accepted.files.length > 0 && (
              <Destination
                t={t}
                handoff={accepted.handoff}
                worktree={worktree}
              />
            )
          }
          actions={
            accepted &&
            staging !== "staged" &&
            staging !== "stale" && (
              <>
                <Tooltip.Button
                  aria-label={t("previewRefresh")}
                  onClick={refresh}
                  disabled={staging !== "idle"}
                  isPending={changes.phase === "loading"}
                  variant="ghost"
                  isIconOnly
                >
                  <Icon glyph={Refresh} />
                </Tooltip.Button>
                {accepted.files.length > 0 && (
                  <Button
                    ref={bequeathFocus}
                    variant="primary"
                    disabled={staging !== "idle" || changes.phase === "loading"}
                    isPending={staging === "sending"}
                    onClick={() => onStage(accepted.handoff)}
                  >
                    {t("apply")}
                  </Button>
                )}
              </>
            )
          }
        >
          {staging === "staged" ? (
            <Notice status="success">
              {t("applied", { repository: repositoryName(worktree) })}
            </Notice>
          ) : staging === "stale" || changes.problem ? (
            <Notice
              status="warning"
              action={{ label: t("previewRefresh"), onClick: refresh }}
            >
              {changes.problem ?? t("previewStale")}
            </Notice>
          ) : !accepted ? (
            <SkeletonList variant="compact" label={t("common.loading")} />
          ) : accepted.files.length ? (
            <DiffFileList
              ref={fileList}
              files={accepted.files.map((item) => fileSummary(item, t))}
              label={t("changes")}
              onSelect={onOpen}
            />
          ) : (
            <Metadata>{t("noChanges")}</Metadata>
          )}
        </PanelSection>
      ) : (
        <ConditionNotice t={t} worktree={worktree} />
      )}
      {task.setup && task.state !== "preparing" && (
        <SetupResult t={t} setup={task.setup} />
      )}
      <PanelSection title={t("details")}>
        <Facts
          layout="rows"
          values={[
            [
              t("folder"),
              location && (
                <bdi dir="ltr">
                  {location.root.hostPath ?? location.root.label}
                </bdi>
              ),
            ],
            [
              t("repository"),
              <bdi dir="ltr">
                {worktree.source.root.hostPath ?? worktree.source.root.label}
              </bdi>,
            ],
            [t("base"), <code dir="ltr">{task.baseCommit}</code>],
          ]}
        />
      </PanelSection>
      {task.state === "ready" && (
        <Toolbar label={t("release")}>
          <Button
            variant="danger-soft"
            disabled={staging === "sending" || staging === "locked"}
            onClick={(event) => onRelease(event.currentTarget)}
          >
            {t("release")}
          </Button>
        </Toolbar>
      )}
    </>
  );
}

/** Opens the worktree's newest session, or starts its first. */
function useTaskSession(context: WorktreeContext, { location }: Worktree) {
  const { runtime, signal, track, openTaskSession } = context;
  const [state, setState] = useState<{ opening: boolean; error?: unknown }>({
    opening: false,
  });
  if (!location || !openTaskSession) return undefined;
  const workspaceId = location.id;

  const open = async () => {
    setState({ opening: true });
    try {
      const { items } = await track((reading) =>
        runtime.sessions.list({ workspaceId, limit: 1 }, reading),
      );
      const { session } =
        items[0] ??
        (
          await track((creating) =>
            runtime.sessions.create(
              { workspaceId, projectId: context.project?.id },
              creating,
            ),
          )
        ).card;
      if (signal.aborted) return;
      await openTaskSession(workspaceId, session.id);
      if (!signal.aborted) setState({ opening: false });
    } catch (error) {
      if (!signal.aborted) setState({ opening: false, error });
    }
  };
  return { ...state, open };
}

function Destination({
  t,
  handoff: { target },
  worktree,
}: {
  t: Translate;
  handoff: Handoff;
  worktree: Worktree;
}) {
  const repository = repositoryName(worktree);
  return target.branch
    ? t("destination", { repository, branch: target.branch })
    : t("destinationDetached", { repository });
}

function ConditionNotice({
  t,
  worktree: { task },
}: {
  t: Translate;
  worktree: Worktree;
}) {
  const condition = conditionOf(task);
  if (!CONDITION_TONE[condition])
    return <Metadata role="status">{t(`about.${condition}`)}</Metadata>;
  return (
    <Notice status="warning" title={t(`state.${condition}`)}>
      {t(`about.${condition}`)}
    </Notice>
  );
}

function SetupResult({ t, setup }: { t: Translate; setup: Setup }) {
  const output = setup.output
    ?.map((block) => ("text" in block ? block.text : block.kind))
    .join("")
    .trimEnd();
  const failed = setup.exitCode !== 0;
  return (
    <PanelSection
      title={t("setup")}
      description={
        failed && (
          <RecordMeta tone="warning">
            {setup.exitCode === undefined
              ? t("setupStopped")
              : t("setupExit", { code: setup.exitCode })}
          </RecordMeta>
        )
      }
    >
      <CodeBlock
        label={t("setup")}
        caption={setup.command}
        labels={codeLabels(t, t("copyOutput"))}
      >
        {output || setup.problem?.message || t("setupSilent")}
      </CodeBlock>
    </PanelSection>
  );
}
