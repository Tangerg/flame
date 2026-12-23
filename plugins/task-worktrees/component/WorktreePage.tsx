import {
  type ReactNode,
  type Ref,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import { ArrowLeft, ChevronLeft, Refresh } from "@flame/icons/react";
import {
  Alert,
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
              task.available && (
                <SessionButton t={t} context={context} worktree={worktree} />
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
                <Alert status="success">
                  <Alert.Indicator />
                  <Alert.Content>
                    <Alert.Title>
                      {t("applied", { repository: repositoryName(worktree) })}
                    </Alert.Title>
                  </Alert.Content>
                </Alert>
              ) : staging === "stale" || changes.problem ? (
                <Alert status="warning">
                  <Alert.Indicator />
                  <Alert.Content>
                    <Alert.Description>
                      {changes.problem ?? t("previewStale")}
                    </Alert.Description>
                  </Alert.Content>
                  <Button variant="tertiary" size="sm" onClick={refresh}>
                    {t("previewRefresh")}
                  </Button>
                </Alert>
              ) : !accepted ? (
                <Metadata role="status">{t("previewLoading")}</Metadata>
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

function SessionButton({
  t,
  context,
  worktree: { session, location },
}: {
  t: Translate;
  context: WorktreeContext;
  worktree: Worktree;
}) {
  const { runtime, signal, track, openTaskSession } = context;
  const [opening, setOpening] = useState<
    { phase: "opening" } | { phase: "failed"; error: unknown }
  >();
  if (!location || !openTaskSession) return null;
  const workspaceId = location.id;

  const open = async () => {
    setOpening({ phase: "opening" });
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
      if (!signal.aborted) setOpening(undefined);
    } catch (error) {
      if (!signal.aborted) setOpening({ phase: "failed", error });
    }
  };

  return (
    <>
      {opening?.phase === "failed" && (
        <Metadata role="alert">
          {failureText(opening.error, t("failed"))}
        </Metadata>
      )}
      <Button
        variant="secondary"
        isPending={opening?.phase === "opening"}
        onClick={() => void open()}
      >
        {t(session ? "open" : "start")}
      </Button>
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
  const tone = CONDITION_TONE[condition];
  if (!tone)
    return <Metadata role="status">{t(`about.${condition}`)}</Metadata>;
  return (
    <Alert status={tone === "danger" ? "danger" : "warning"}>
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Title>{t(`state.${condition}`)}</Alert.Title>
        <Alert.Description>{t(`about.${condition}`)}</Alert.Description>
      </Alert.Content>
    </Alert>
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
        labels={{
          copy: t("copyOutput"),
          wrap: t("wrap"),
          unwrap: t("unwrap"),
        }}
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
      <CodeWrapButton labels={{ wrap: t("wrap"), unwrap: t("unwrap") }} />
    </>
  );
}
