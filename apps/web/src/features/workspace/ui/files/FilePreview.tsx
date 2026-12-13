import { useWorkspace } from "@/features/workspace/public/workspace";
import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ComponentProps, type Ref, type ReactNode, type RefObject } from "react";
import { fileExtension, splitFilePath } from "@/lib/path";
import { fileKind } from "@/lib/fileKind";
import { fileRangeText } from "@/lib/format";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { WORKSPACE_FILE_RENDERER } from "@/features/workspace/public/views";
import { DataError, DataView, SkeletonList } from "@/ui/index";
import { compactFilePathOverflows, FilePath } from "@/ui/atoms/file-path";
import { Alert, ToggleButtonGroup, ToggleButton } from "@flame/ui";
import { Icon, fileIconName } from "@/ui/index";
import {
  Button,
  EmptyState,
  handoffFocus,
  Tooltip,
  useClampedText,
  useContentVisible,
  useCopy,
  vocab,
} from "@flame/ui";
import { face } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { WorkspaceViewLayout } from "@/features/workspace/ui/WorkspaceViewLayout";
import { type ActiveSessionWorkspaceSelection } from "@/features/agent/public/session";
import {
  type WorkspaceFileMode,
  type WorkspaceFileViewer,
} from "@/features/workspace/application/navigationState";
import { useRendererChoice } from "@/features/plugins/public/renderers";
import { fileRendererCandidates } from "@/features/workspace/application/fileRenderer";
import { isUnsupportedMethod } from "@/lib/rpcErrors";
import {
  type LocalFileActions,
  LocalFileFeedback,
} from "@/features/workspace/ui/files/LocalFileFeedback";
import {
  FilePageAction,
  FileReadingBody,
  GoToLine,
  useFileReaderInput,
  useRetiringControlFocus,
} from "@/features/workspace/ui/files/FileReader";
import { describeFileRead, useFileReadWindow } from "@/features/workspace/ui/files/fileReadWindow";

const styles = stylex.create({
  textBox: { display: "block" },
  readStatus: { display: "inline-block", maxWidth: "100%" },
});

function filenameClips(node: HTMLElement): boolean {
  return node.scrollWidth > node.clientWidth;
}

function FilePreviewMode({
  mode,
  onChange,
  ref,
}: {
  mode: WorkspaceFileMode;
  onChange: (mode: WorkspaceFileMode) => void;
  ref: Ref<HTMLDivElement>;
}) {
  const t = useT();
  return (
    <ToggleButtonGroup
      ref={ref}
      aria-label={t("file.mode")}
      disallowEmptySelection
      value={[mode]}
      onValueChange={([next]) => next !== undefined && onChange(next)}
    >
      <ToggleButton value="rendered">{t("file.mode.rendered")}</ToggleButton>
      <ToggleButton value="source">{t("file.mode.source")}</ToggleButton>
    </ToggleButtonGroup>
  );
}

function FileDirectory({ directory, path }: { directory: string; path: string }) {
  const label = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(label, directory, undefined, compactFilePathOverflows);
  return (
    <Tooltip disabled={!clipped}>
      <span
        dir="ltr"
        role={clipped ? "group" : undefined}
        aria-label={clipped ? directory : undefined}
        tabIndex={clipped ? 0 : undefined}
        {...stylex.props(styles.textBox, face.mono)}
      >
        <FilePath ref={label} path={directory} nativeTitle={false} />
      </span>
      <Tooltip.Content placement="bottom start">
        <bdi dir="ltr">{path}</bdi>
      </Tooltip.Content>
    </Tooltip>
  );
}

function FileReadFeedback({
  error,
  fetching,
  pageErrorTitle,
  jumpFailureTitle,
  icon,
  retryRef,
  focusTarget,
  onRetry,
}: {
  error: unknown;
  fetching: boolean;
  pageErrorTitle: string | undefined;
  jumpFailureTitle: string | undefined;
  icon: ReturnType<typeof fileIconName>;
  retryRef: Ref<HTMLDivElement>;
  focusTarget: RefObject<HTMLDivElement | null>;
  onRetry: () => unknown;
}) {
  const t = useT();
  if (fetching) return <SkeletonList count={1} variant="compact" label={t("common.loading")} />;
  if (pageErrorTitle !== undefined && !isUnsupportedMethod(error))
    return (
      <Alert ref={retryRef} role="group" status="danger">
        <Alert.Content>
          <Alert.Description>{pageErrorTitle}</Alert.Description>
        </Alert.Content>
        <Button size="sm" variant="tertiary" onClick={() => void onRetry()}>
          {t("common.retry")}
        </Button>
      </Alert>
    );
  return (
    <DataError
      failure={error}
      focusTarget={focusTarget}
      unsupported={{ icon, sub: t("file.readRefreshError.sub"), size: "compact" }}
      onRetry={onRetry}
      title={jumpFailureTitle ?? t("file.readRefreshError.title")}
      sub={t("file.readRefreshError.sub")}
      size="compact"
    />
  );
}

function UnsupportedFile({
  path,
  title,
  cwd,
  fileActions,
}: {
  path: string;
  title: string;
  cwd: string | undefined;
  fileActions: LocalFileActions;
}) {
  const t = useT();
  const workspaceAccess = useWorkspace();
  return (
    <EmptyState
      icon={iconGlyph(fileIconName(path))}
      title={title}
      action={
        cwd &&
        workspaceAccess.local.available() && (
          <Button onClick={() => fileActions.open(cwd, path)} variant="ghost" size="sm">
            {t("file.open")}
          </Button>
        )
      }
    />
  );
}

function FilePreviewActions({
  path,
  cwd,
  rendererControl,
  onGoToLine,
  fileActions,
}: {
  path: string;
  cwd: string | undefined;
  rendererControl: ReactNode;
  onGoToLine: ((line: number) => void) | undefined;
  fileActions: LocalFileActions;
}) {
  const t = useT();
  const workspaceAccess = useWorkspace();
  const copy = useCopy(path, t("file.copyPath"));
  return (
    <>
      {rendererControl}
      {onGoToLine && <GoToLine key={path} onGo={onGoToLine} />}
      <Tooltip>
        <Button
          aria-label={t("file.copyPath")}
          onClick={() => void copy()}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon name="copy" size="sm" />
        </Button>
        <Tooltip.Content>{t("file.copyPath")}</Tooltip.Content>
      </Tooltip>
      {cwd && workspaceAccess.local.available() && (
        <Tooltip>
          <Button
            aria-label={t("file.reveal")}
            onClick={() => fileActions.reveal(cwd, path)}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon name="folder-open" size="sm" />
          </Button>
          <Tooltip.Content>{t("file.reveal")}</Tooltip.Content>
        </Tooltip>
      )}
    </>
  );
}

function fileSubline({
  directory,
  range,
  statusLabel,
  statusTone,
}: {
  directory: ReactNode;
  range: string | undefined;
  statusLabel: string | undefined;
  statusTone: "accent" | "danger" | "muted";
}): ReactNode {
  if (!directory && !range && !statusLabel) return undefined;
  return (
    <>
      {directory}
      {range}
      {range && statusLabel && " "}
      {statusLabel && (
        <span aria-hidden="true" {...stylex.props(styles.readStatus, vocab[statusTone])}>
          {statusLabel}
        </span>
      )}
    </>
  );
}

// A rejected opening line retries from the start; a failed read or page keeps
// focus in the reader while it recovers.
function readRecovery({
  rejectedInitialLine,
  pageFailed,
  scrollPort,
  onOpenFromStart,
  refetch,
}: {
  rejectedInitialLine: boolean;
  pageFailed: boolean;
  scrollPort: RefObject<HTMLDivElement | null>;
  onOpenFromStart: () => void;
  refetch: () => unknown;
}) {
  return {
    onRetry: rejectedInitialLine ? onOpenFromStart : refetch,
    focusTarget: pageFailed || rejectedInitialLine ? scrollPort : undefined,
  };
}

// Read navigation needs a mounted live region even when the heading has no visible metadata.
function FileReadNotice({
  announcement,
  feedback,
  fileActions,
  focusTarget,
}: {
  announcement: string | undefined;
  feedback: ComponentProps<typeof FileReadFeedback> | undefined;
  fileActions: LocalFileActions;
  focusTarget: RefObject<HTMLDivElement | null>;
}) {
  return (
    <>
      <span role="status" aria-atomic="true" className="sr-only">
        {announcement}
      </span>
      <div role="status">{feedback && <FileReadFeedback {...feedback} />}</div>
      <LocalFileFeedback actions={fileActions} focusTarget={focusTarget} />
    </>
  );
}

export function FilePreview({
  workspace,
  viewer,
  headerTitle,
  folderVisitId,
  navigation,
  fileActions,
}: {
  workspace: ActiveSessionWorkspaceSelection;
  viewer: WorkspaceFileViewer;
  headerTitle?: string;
  folderVisitId?: string;
  navigation?: ReactNode;
  fileActions: LocalFileActions;
}) {
  const workspaceAccess = useWorkspace();
  const visible = useContentVisible();

  const t = useT();
  const { path } = viewer.intent;
  const scrollPort = useRef<HTMLDivElement>(null);
  const readingBody = useRef<HTMLDivElement>(null);
  const sourceBody = useRef<HTMLDivElement>(null);
  const renderers = useExtensionPoint(WORKSPACE_FILE_RENDERER);
  const extension = fileExtension(path);
  const { renderer, control } = useRendererChoice(
    "file",
    extension,
    fileRendererCandidates(renderers, extension),
  );
  const {
    cwd,
    read: { isFetching, error, refetch },
    page,
    targetLine,
    data,
    cached,
    positionReset,
    loading,
    shown,
    unsupported,
    wholeFile,
    mode,
    canRender,
    modeSwitch,
    showRendered,
    shouldCenterTarget,
    onScroll,
    retainedPrevious,
    awaitingPrevious,
    displayedViewer,
    setDisplayedMode,
    requestPending,
    retainedPending,
    pagePending,
    moreBefore,
    moreAfter,
    paging,
    goToLine,
    openFromStart,
  } = useFileReadWindow(workspace, viewer, scrollPort, {
    visible,
    folderVisitId,
    rendererAvailable: renderer !== undefined,
    readingBody,
    sourceBody,
  });

  const { onKeyDown, onCopy, ...reader } = useFileReaderInput(
    data?.content,
    readingBody,
    sourceBody,
  );

  const retained = shown && !unsupported;
  const readingControlRef = useRetiringControlFocus(scrollPort, visible && retained);

  const icon = fileIconName(path);
  const { name, directory } = splitFilePath(path);
  const {
    refreshFailed,
    rejectedJump,
    rejectedInitialLine,
    jumpFailureTitle,
    jumpLabel,
    pageError,
    readError,
  } = describeFileRead(t, {
    page,
    targetLine,
    error,
    invalidRequest: workspaceAccess.errors.isInvalidReadRequest(error),
    retained,
    retainedPrevious,
    awaitingPrevious,
    retainedPending,
    requestPending,
  });

  const readable = data !== undefined && !unsupported;
  const canOpenFromStart = readable && targetLine > 0 && !wholeFile;
  const navigationStatus =
    !page && targetLine === 0 && retainedPending ? t("common.loading") : jumpLabel;
  const cachedStatus =
    readable && cached && (!refreshFailed || pageError !== undefined)
      ? t("file.readRefreshError.sub")
      : undefined;
  const statusLabel =
    navigationStatus ??
    cachedStatus ??
    (positionReset ? t("file.readPosition.updated") : undefined);
  const sub = fileSubline({
    directory: directory ? <FileDirectory directory={directory} path={path} /> : undefined,
    range: readable && (moreBefore || moreAfter) ? fileRangeText(t, data) : undefined,
    statusLabel,
    statusTone: rejectedJump ? "danger" : navigationStatus ? "accent" : "muted",
  });
  const showIdentity = headerTitle !== name || sub !== undefined;
  const nameRef = useRef<HTMLSpanElement>(null);
  const nameClamped = useClampedText(
    nameRef,
    showIdentity ? name : undefined,
    undefined,
    filenameClips,
  );
  const unsupportedTitle = unsupported
    ? t(fileKind(path) === "image" ? "file.unsupported.image" : "file.unsupported.binary")
    : undefined;
  const failure = retained ? undefined : error;
  const failureTitle =
    !unsupported && !loading && failure != null
      ? isUnsupportedMethod(failure)
        ? t("runtime.unsupported.title")
        : readError.title
      : undefined;
  const sourcePaging =
    readable && !loading && failure == null && !showRendered
      ? { ...paging, failed: pageError !== undefined }
      : undefined;
  const quotedVersion = displayedViewer.intent.expectedSha256;
  const versionNotice =
    quotedVersion &&
    shown &&
    data &&
    !cached &&
    !isFetching &&
    error == null &&
    (data.version.sha256 !== quotedVersion || data.version.path !== displayedViewer.intent.path)
      ? t("file.quote.versionChanged")
      : undefined;

  return (
    <WorkspaceViewLayout
      scrollRef={scrollPort}
      scrollInset="flush"
      scrollLabel={path}
      onScrollKeyDown={onKeyDown}
      onScrollCopy={onCopy}
      onScroll={onScroll}
      beforeScroll={
        <>
          <FileReadNotice
            announcement={
              unsupportedTitle ??
              failureTitle ??
              versionNotice ??
              statusLabel ??
              (loading || pagePending ? t("common.loading") : undefined)
            }
            feedback={
              refreshFailed
                ? {
                    error,
                    fetching: isFetching,
                    pageErrorTitle: pageError?.title,
                    jumpFailureTitle,
                    icon,
                    retryRef: readingControlRef,
                    focusTarget: scrollPort,
                    onRetry: refetch,
                  }
                : undefined
            }
            fileActions={fileActions}
            focusTarget={scrollPort}
          />
          {versionNotice && (
            <Alert role="group" status="warning">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{versionNotice}</Alert.Description>
              </Alert.Content>
            </Alert>
          )}
          <FilePageAction edge="earlier" paging={sourcePaging} />
        </>
      }
      navigation={navigation}
      icon={showIdentity ? <Icon name={icon} size="sm" /> : undefined}
      identity={
        showIdentity ? (
          <Tooltip disabled={!nameClamped}>
            <span
              ref={nameRef}
              role={nameClamped ? "group" : undefined}
              aria-label={nameClamped ? name : undefined}
              tabIndex={nameClamped ? 0 : undefined}
              {...stylex.props(styles.textBox, vocab.truncate)}
            >
              {name}
            </span>
            <Tooltip.Content>
              <span dir="ltr">{path}</span>
            </Tooltip.Content>
          </Tooltip>
        ) : undefined
      }
      sub={sub}
      controls={
        modeSwitch ? (
          <FilePreviewMode ref={readingControlRef} mode={mode} onChange={setDisplayedMode} />
        ) : canOpenFromStart ? (
          <Button
            onClick={(event) => {
              handoffFocus(event.currentTarget, scrollPort.current);
              openFromStart();
            }}
            variant="ghost"
            size="sm"
          >
            {t("file.openFromStart")}
          </Button>
        ) : undefined
      }
      actions={
        <FilePreviewActions
          path={path}
          cwd={cwd}
          rendererControl={canRender ? control : undefined}
          onGoToLine={readable ? goToLine : undefined}
          fileActions={fileActions}
        />
      }
    >
      {unsupportedTitle !== undefined ? (
        <UnsupportedFile path={path} title={unsupportedTitle} cwd={cwd} fileActions={fileActions} />
      ) : (
        <DataView
          items={data ? [data] : []}
          isLoading={loading}
          failure={failure}
          {...readRecovery({
            rejectedInitialLine,
            pageFailed: pageError !== undefined,
            scrollPort,
            onOpenFromStart: openFromStart,
            refetch,
          })}
          skeletonCount={12}
          loadingLabel={null}
          error={readError}
        >
          {(items) => (
            <FileReadingBody
              file={items[0]!}
              path={path}
              cwd={cwd}
              targetLine={displayedViewer.page ? 0 : displayedViewer.intent.line}
              intent={shown ? displayedViewer.intent : null}
              shouldCenterTarget={shouldCenterTarget}
              reader={reader}
              renderer={showRendered ? renderer : undefined}
              previewRef={readingControlRef}
              paging={sourcePaging}
            />
          )}
        </DataView>
      )}
    </WorkspaceViewLayout>
  );
}
