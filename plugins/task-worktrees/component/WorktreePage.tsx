import { type ReactNode, type RefObject, useLayoutEffect, useRef } from "react";
import { codeLabels, type Translate } from "@flame/component-sdk";
import { Refresh } from "@flame/icons/react";
import {
  Button,
  CodeBlock,
  DiffFileHeader,
  DiffFileList,
  recordRow,
  type PatchReaderFile,
  type PatchPart,
  Facts,
  Icon,
  InlineLiteral,
  bequeathFocus,
  Metadata,
  Notice,
  PanelHeader,
  PatchReader,
  RecordPanel,
  PanelSection,
  RecordMeta,
  Toolbar,
  Tooltip,
  useContentVisible,
  SkeletonList,
} from "@flame/ui";
import type { Handoff, HandoffFile, Setup } from "@flame/runtime-client/wire";
import { useSessionAttempts, WorktreeSession } from "./WorktreeSession";
import { type HandoffPosition, useHandoff } from "./useHandoff";
import {
  conditionOf,
  CONDITION_TONE,
  repositoryName,
  type Worktree,
  type WorktreeContext,
  worktreeTitle,
} from "./worktrees";

export type Staging = "idle" | "sending" | "staged" | "stale" | "locked";

function describeFile(file: HandoffFile, t: Translate): PatchReaderFile {
  const { path, oldPath, fragments, kind, addedLines, deletedLines } = file;
  const added = kind === "added" || kind === "untracked";
  const single = added || kind === "deleted" || fragments.length > 1;
  const patches = fragments.map((source): PatchPart => {
    if (source.includes("\nGIT binary patch\n")) return { kind: "binary" };
    if (!source.includes("\n@@ ")) return { kind: "metadata" };
    return { kind: single ? "single" : "comparison", source };
  });
  const binary = patches.some((patch) => patch.kind === "binary");
  let status;
  if (added) {
    status = t("fileAdded");
  } else if (kind === "deleted") {
    status = t("fileDeleted");
  } else if (kind === "renamed") {
    status = t("fileRenamed");
  } else if (binary) {
    status = t("fileModified");
  }
  return {
    path,
    patches,
    status,
    added: addedLines,
    removed: deletedLines,
    binary,
    previous: oldPath ? { path: oldPath, label: t("renamedFrom") } : undefined,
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
  reload(): void;
  reloading: boolean;
  onStage(handoff: Handoff): void;
  onRestart(): void;
  onRelease(opener: HTMLElement): void;
}

export function WorktreePage({
  t,
  locale,
  context,
  visit,
  worktree,
  missing,
  remember,
  viewportRef,
  scope,
  controls,
  feedback,
  children,
  onClose,
  ...actions
}: PageActions & {
  t: Translate;
  locale: string;
  context: WorktreeContext;
  visit?: Visit;
  worktree?: Worktree;
  missing: boolean;
  remember(position: HandoffPosition | undefined): void;
  viewportRef: RefObject<HTMLDivElement | null>;
  scope: string;
  controls: ReactNode;
  feedback: ReactNode;
  children: ReactNode;
  onClose(): void;
}) {
  const visible = useContentVisible();
  const attempts = useSessionAttempts();
  const changes = useHandoff({
    t,
    context,
    worktree,
    resume: visit?.resume,
    remember,
  });
  const { accepted } = changes;
  const reading = accepted?.reading;
  const file = accepted?.handoff.files.find(
    (item) => item.path === reading?.path,
  );
  const selected = file && describeFile(file, t);
  const scrollKey = file ?? accepted?.handoff;
  const positioned = useRef<typeof scrollKey>(undefined);
  const fileHeading = useRef<HTMLHeadingElement>(null);
  const fileList = useRef<HTMLElement>(null);
  const pendingFocus = useRef<
    { target: "file" } | { target: "list"; path: string }
  >(undefined);

  useLayoutEffect(() => {
    const body = viewportRef.current;
    if (!reading) {
      positioned.current = undefined;
      pendingFocus.current = undefined;
      return;
    }
    if (!visible || !body?.clientHeight || positioned.current === scrollKey) {
      return;
    }
    positioned.current = scrollKey;
    const focus = pendingFocus.current;
    pendingFocus.current = undefined;
    if (focus?.target === "list" && fileList.current) {
      recordRow(fileList.current, focus.path)?.focus();
    } else {
      body.scrollTop = reading.top;
      if (focus?.target === "file") {
        fileHeading.current?.focus({ preventScroll: true });
      }
    }
  }, [visible, scrollKey, reading, viewportRef]);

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
      bodyViewportRef={viewportRef}
      bodyScrollKey={scrollKey}
      style={file ? { maxWidth: "none" } : undefined}
      onScrollCapture={(event) => {
        const body = viewportRef.current;
        if (visible && body?.clientHeight && event.target === body && reading) {
          changes.read({ ...reading, top: body.scrollTop });
        }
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
          heading: selected && (
            <DiffFileHeader ref={fileHeading} compact file={selected} />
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
            selected && reading ? (
              <PatchReader
                inRecord
                file={selected}
                labels={{
                  split: t("split"),
                  binary: t("binary"),
                  noTextChanges: t("noTextChanges"),
                  wrap: t("common.wrap"),
                  unwrap: t("common.unwrap"),
                }}
                layout={reading.layout}
                onLayoutChange={(layout) =>
                  changes.read({
                    ...reading,
                    layout,
                    top: viewportRef.current?.scrollTop ?? reading.top,
                  })
                }
              />
            ) : worktree ? (
              <WorktreeDetails
                t={t}
                locale={locale}
                context={context}
                attempts={attempts}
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

function WorktreeDetails({
  t,
  locale,
  context,
  attempts,
  worktree,
  changes,
  staging,
  reload,
  reloading,
  fileList,
  onOpen,
  onStage,
  onRestart,
  onRelease,
}: PageActions & {
  t: Translate;
  locale: string;
  context: WorktreeContext;
  worktree: Worktree;
  attempts: ReturnType<typeof useSessionAttempts>;
  changes: ReturnType<typeof useHandoff>;
  fileList: RefObject<HTMLElement | null>;
  onOpen(path: string): void;
}) {
  const { task, location } = worktree;
  const { accepted } = changes;
  const refresh = () => {
    onRestart();
    changes.refresh();
  };
  return (
    <>
      {task.available && location?.state === "ready" && (
        <WorktreeSession
          key={task.id}
          t={t}
          locale={locale}
          context={context}
          workspaceId={location.id}
          attempts={attempts}
          worktree={worktree}
          reload={reload}
          reloading={reloading}
        />
      )}
      {task.available ? (
        <PanelSection
          title={t("changes")}
          description={
            accepted &&
            staging !== "staged" &&
            accepted.handoff.files.length > 0 && (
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
                {accepted.handoff.files.length > 0 && (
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
          ) : accepted.handoff.files.length ? (
            <DiffFileList
              ref={fileList}
              files={accepted.handoff.files.map((item) =>
                describeFile(item, t),
              )}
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
            [t("base"), <InlineLiteral>{task.baseCommit}</InlineLiteral>],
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
  if (!CONDITION_TONE[condition]) {
    return <Metadata role="status">{t(`about.${condition}`)}</Metadata>;
  }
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
