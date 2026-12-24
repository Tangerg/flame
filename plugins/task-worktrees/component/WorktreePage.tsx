import {
  type ReactNode,
  type Ref,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { codeLabels, failureText, type Translate } from "@flame/component-sdk";
import { ArrowLeft, ChevronLeft, Refresh } from "@flame/icons/react";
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
  isImeKey,
  ListBox,
  Metadata,
  Notice,
  Panel,
  PanelSection,
  PanelTitle,
  RecordMeta,
  Select,
  Toolbar,
  Tooltip,
  useContentVisible,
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

export function WorktreePage({
  t,
  context,
  worktree,
  resume,
  remember,
  heading,
  staging,
  feedback,
  onStage,
  onRestart,
  onRelease,
  onClose,
}: {
  t: Translate;
  context: WorktreeContext;
  worktree: Worktree;
  resume?: HandoffPosition;
  remember(position: HandoffPosition | undefined): void;
  heading: Ref<HTMLHeadingElement>;
  staging: Staging;
  feedback: ReactNode;
  onStage(handoff: Handoff): void;
  onRestart(): void;
  onRelease(opener: HTMLElement): void;
  onClose(): void;
}) {
  const visible = useContentVisible();
  const { task, location } = worktree;
  const title = worktreeTitle(worktree, t);
  const session = useTaskSession(context, worktree);
  const changes = useHandoff({ t, context, worktree, resume, remember });
  const { accepted } = changes;
  const reading = accepted?.reading;
  const file = accepted?.files.find((item) => item.path === reading?.path);
  const scrollKey = file ?? accepted?.handoff;
  const viewport = useRef<HTMLDivElement>(null);
  const positioned = useRef<typeof scrollKey>(undefined);
  const fileHeading = useRef<HTMLHeadingElement>(null);
  const fileList = useRef<HTMLElement>(null);
  const pendingFocus = useRef<
    { target: "file" } | { target: "list"; path: string }
  >(undefined);
  const refresh = () => {
    onRestart();
    changes.refresh();
  };

  useLayoutEffect(() => {
    const body = viewport.current;
    if (!visible || !body?.clientHeight || positioned.current === scrollKey)
      return;
    positioned.current = scrollKey;
    body.scrollTop = reading?.top ?? 0;
    const focus = pendingFocus.current;
    pendingFocus.current = undefined;
    if (focus?.target === "file")
      fileHeading.current?.focus({ preventScroll: true });
    else if (focus?.target === "list" && fileList.current)
      diffFileRow(fileList.current, focus.path)?.focus();
  }, [visible, scrollKey, reading]);

  function back() {
    if (file && reading) {
      pendingFocus.current = { target: "list", path: file.path };
      changes.read({ layout: reading.layout, top: 0 });
    } else {
      onClose();
    }
  }

  return (
    <Panel
      label={title}
      bodyViewportRef={viewport}
      bodyScrollKey={scrollKey}
      style={file ? { maxWidth: "none" } : undefined}
      onScrollCapture={(event) => {
        const body = viewport.current;
        if (visible && body?.clientHeight && event.target === body && reading)
          changes.read({ ...reading, top: body.scrollTop });
      }}
      onKeyDown={(event) => {
        if (
          staging === "sending" ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        back();
      }}
      controls={
        file && reading ? (
          <>
            <DiffFileHeader
              ref={fileHeading}
              compact
              file={fileSummary(file, t)}
            />
            <Toolbar
              label={t("changes")}
              actions={
                file.patches.some(
                  (patch) => patch.hasLines && !patch.binary,
                ) && (
                  <DiffLayoutActions
                    t={t}
                    layout={reading.layout}
                    onChange={(layout) =>
                      changes.read({
                        ...reading,
                        layout,
                        top: viewport.current?.scrollTop ?? reading.top,
                      })
                    }
                  />
                )
              }
            >
              <Button variant="ghost" size="sm" onClick={back}>
                <Icon glyph={ArrowLeft} size="sm" />
                {t("changes")}
              </Button>
            </Toolbar>
          </>
        ) : (
          <Toolbar
            label={title}
            actions={
              task.available &&
              session && (
                <Button
                  variant="tertiary"
                  isPending={session.opening}
                  onClick={() => void session.open()}
                >
                  {t(worktree.session ? "common.openSession" : "start")}
                </Button>
              )
            }
          >
            <Tooltip>
              <Button
                aria-label={t("back")}
                onClick={back}
                disabled={staging === "sending"}
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon glyph={ChevronLeft} size="sm" />
              </Button>
              <Tooltip.Content>{t("back")}</Tooltip.Content>
            </Tooltip>
            <PanelTitle
              ref={heading}
              tabIndex={-1}
              size="sm"
              aria-level={2}
              style={{ flexBasis: 0 }}
            >
              {title}
            </PanelTitle>
          </Toolbar>
        )
      }
    >
      {file && reading ? (
        // The panel owns vertical scrolling. Keep its horizontal code regions
        // from shrinking into vertical scrollers as direct flex children.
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
                layout={reading.layout}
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
      ) : (
        <>
          {session?.error !== undefined && (
            <Notice status="danger" title={t("sessionFailed")}>
              {failureText(session.error)}
            </Notice>
          )}
          {feedback}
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
                      <Icon glyph={Refresh} size="md" />
                    </Tooltip.Button>
                    {accepted.files.length > 0 && (
                      <Button
                        variant="primary"
                        disabled={
                          staging !== "idle" || changes.phase === "loading"
                        }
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
                <p role="status">{t("common.loading")}</p>
              ) : accepted.files.length ? (
                <DiffFileList
                  ref={fileList}
                  files={accepted.files.map((item) => fileSummary(item, t))}
                  label={t("changes")}
                  onSelect={(path) => {
                    pendingFocus.current = { target: "file" };
                    changes.read({
                      path,
                      layout: accepted.reading.layout,
                      top: 0,
                    });
                  }}
                />
              ) : (
                <Metadata>{t("noChanges")}</Metadata>
              )}
            </PanelSection>
          ) : (
            <ConditionNotice t={t} worktree={worktree} />
          )}
          {task.setup && <SetupResult t={t} setup={task.setup} />}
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
                    {worktree.source.root.hostPath ??
                      worktree.source.root.label}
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
      )}
    </Panel>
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
  const tone = CONDITION_TONE[condition];
  if (!tone)
    return <Metadata role="status">{t(`about.${condition}`)}</Metadata>;
  return (
    <Notice
      status={tone === "danger" ? "danger" : "warning"}
      title={t(`state.${condition}`)}
    >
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

function DiffLayoutActions({
  t,
  layout,
  onChange,
}: {
  t: Translate;
  layout: HandoffReading["layout"];
  onChange(layout: HandoffReading["layout"]): void;
}) {
  return (
    <>
      <Select
        value={layout}
        onValueChange={(value) =>
          onChange(value === "split" ? "split" : "unified")
        }
        items={[
          { value: "unified", label: t("unified") },
          { value: "split", label: t("split") },
        ]}
      >
        <Select.Trigger aria-label={t("layout")}>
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
      <CodeWrapButton
        labels={{ wrap: t("common.wrap"), unwrap: t("common.unwrap") }}
      />
    </>
  );
}
