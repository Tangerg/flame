import { useWorkspace } from "@/features/workspace/public/workspace";
import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  useRef,
  type ComponentProps,
  type Ref,
  type ReactNode,
  type RefObject,
} from "react";
import { fileExtension, splitFilePath } from "@/lib/path";
import { fileKind } from "@/lib/fileKind";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { WORKSPACE_FILE_RENDERER } from "@/features/workspace/public/views";
import { DataError, DataView, SkeletonList } from "@/ui/index";
import { Segmented, SystemMessage } from "@flame/ui";
import { Icon, fileIconName } from "@/ui/index";
import {
  BackButton,
  Button,
  EmptyState,
  handoffFocus,
  IconButton,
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
import { closeWorkspaceFile } from "@/features/workspace/public/navigation";
import {
  type WorkspaceFileIntent,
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
import {
  coversWholeFile,
  describeFileRead,
  fileRangeSummary,
  useFileReadWindow,
} from "@/features/workspace/ui/files/fileReadWindow";

const styles = stylex.create({
  directory: { display: "block", overflowWrap: "anywhere" },
  readStatus: { display: "inline-block", maxWidth: "100%" },
  // A bounded basename leaves room for the reading controls in a narrow header.
  identityName: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    overflow: "hidden",
    minWidth: 0,
    overflowWrap: "anywhere",
  },
});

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
    <Segmented
      ref={ref}
      value={mode}
      onChange={onChange}
      ariaLabel={t("file.mode")}
      options={[
        { value: "rendered", label: t("file.mode.rendered") },
        { value: "source", label: t("file.mode.source") },
      ]}
    />
  );
}

function FileDirectory({ directory }: { directory: string }) {
  return (
    <span dir="ltr" {...stylex.props(styles.directory, face.mono)}>
      {/* Prefer directory boundaries before emergency wrapping without changing the path text. */}
      {directory.split("/").map((component, index) => (
        <Fragment key={index}>
          {index > 0 && (
            <>
              /<wbr />
            </>
          )}
          {component}
        </Fragment>
      ))}
    </span>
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
      <SystemMessage
        ref={retryRef}
        role="group"
        variant="error"
        hideIcon
        action={{ label: t("common.retry"), onClick: () => void onRetry() }}
      >
        {pageErrorTitle}
      </SystemMessage>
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
  cwd,
  fileActions,
}: {
  path: string;
  cwd: string | undefined;
  fileActions: LocalFileActions;
}) {
  const t = useT();
  const workspaceAccess = useWorkspace();
  return (
    <EmptyState
      icon={iconGlyph(fileIconName(path))}
      title={t(fileKind(path) === "image" ? "file.unsupported.image" : "file.unsupported.binary")}
      action={
        cwd &&
        workspaceAccess.local.available() && (
          <Button size="sm" onClick={() => fileActions.open(cwd, path)}>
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
      <IconButton
        icon={iconGlyph("copy")}
        size="sm"
        aria-label={t("file.copyPath")}
        onClick={() => void copy()}
      />
      {cwd && workspaceAccess.local.available() && (
        <IconButton
          icon={iconGlyph("folder-open")}
          size="sm"
          aria-label={t("file.reveal")}
          onClick={() => fileActions.reveal(cwd, path)}
        />
      )}
    </>
  );
}

// A renderer presents only a whole file the reader can read.
function renderedPresentation({
  rendererAvailable,
  wholeFile,
  mode,
  unsupported,
}: {
  rendererAvailable: boolean;
  wholeFile: boolean;
  mode: WorkspaceFileMode;
  unsupported: boolean;
}) {
  const canRender = wholeFile && !unsupported;
  return {
    canRender,
    modeSwitch: canRender && rendererAvailable,
    showRendered: rendererAvailable && wholeFile && mode === "rendered",
  };
}

function fileSubline({
  directory,
  range,
  statusLabel,
  rejectedJump,
}: {
  directory: string;
  range: string | undefined;
  statusLabel: string | undefined;
  rejectedJump: boolean;
}): ReactNode {
  if (!directory && !range && !statusLabel) return undefined;
  return (
    <>
      {directory && <FileDirectory directory={directory} />}
      {range}
      {range && statusLabel && " "}
      {statusLabel && (
        <span
          aria-hidden="true"
          {...stylex.props(styles.readStatus, rejectedJump ? vocab.negative : vocab.accent)}
        >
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
  backRef,
  fileActions,
  onOpenFromStart,
}: {
  workspace: ActiveSessionWorkspaceSelection;
  viewer: WorkspaceFileViewer;
  backRef?: Ref<HTMLButtonElement>;
  fileActions: LocalFileActions;
  onOpenFromStart: () => WorkspaceFileIntent;
}) {
  const workspaceAccess = useWorkspace();
  const visible = useContentVisible();

  const t = useT();
  const { path, line: targetLine } = viewer.intent;
  const scrollPort = useRef<HTMLDivElement>(null);
  const {
    cwd,
    read: { isPlaceholderData, isFetching, error, refetch },
    page,
    data,
    loading,
    shown,
    retainedPrevious,
    awaitingPrevious,
    displayedRead,
    displayedViewer,
    setDisplayedMode,
    retainedPending,
    pagePending,
    moreBefore,
    moreAfter,
    paging,
    goToLine,
    openFromStart,
  } = useFileReadWindow(workspace, viewer, scrollPort, onOpenFromStart);

  const renderers = useExtensionPoint(WORKSPACE_FILE_RENDERER);
  const extension = fileExtension(path);
  const { renderer, control } = useRendererChoice(
    "file",
    extension,
    fileRendererCandidates(renderers, extension),
  );
  const mode = displayedViewer.mode ?? (displayedViewer.intent.line > 0 ? "source" : "rendered");

  const { onKeyDown, onCopy, ...reader } = useFileReaderInput(data?.content);

  const unsupported = workspaceAccess.errors.isUnsupportedFile(error);
  const retained = shown && !unsupported;
  const wholeFile = data !== undefined && coversWholeFile(data, moreBefore, moreAfter);
  const { canRender, modeSwitch, showRendered } = renderedPresentation({
    rendererAvailable: renderer !== undefined,
    wholeFile,
    mode,
    unsupported,
  });
  const readingControlRef = useRetiringControlFocus(scrollPort, visible && retained);

  const icon = fileIconName(path);
  const { name, directory } = splitFilePath(path);
  const nameRef = useRef<HTMLSpanElement>(null);
  const nameClamped = useClampedText(nameRef, path);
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
    placeholderFetching: isPlaceholderData && isFetching,
  });

  const readable = data !== undefined && !unsupported;
  const canOpenFromStart = readable && targetLine > 0 && !wholeFile;
  const statusLabel =
    !page && targetLine === 0 && retainedPending ? t("common.loading") : jumpLabel;
  const failure = retained ? undefined : error;
  const sourcePaging =
    readable && !loading && failure == null && !showRendered
      ? { ...paging, failed: pageError !== undefined }
      : undefined;

  return (
    <WorkspaceViewLayout
      scrollRef={scrollPort}
      scrollInset="flush"
      scrollLabel={path}
      onScrollKeyDown={onKeyDown}
      onScrollCopy={onCopy}
      beforeScroll={
        <>
          <FileReadNotice
            announcement={pagePending ? t("common.loading") : statusLabel}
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
          <FilePageAction edge="earlier" paging={sourcePaging} />
        </>
      }
      navigation={
        backRef && (
          <BackButton
            ref={backRef}
            aria-label={t("dock.tabs.close", { title: t("workspace.view.title.filePreview") })}
            data-chrome-focus=""
            onClick={closeWorkspaceFile.bind(null, workspaceAccess)}
          />
        )
      }
      icon={<Icon name={icon} size="sm" />}
      identity={
        <Tooltip label={<span dir="ltr">{path}</span>} disabled={!nameClamped}>
          <span
            ref={nameRef}
            role={nameClamped ? "group" : undefined}
            aria-label={nameClamped ? name : undefined}
            tabIndex={nameClamped ? 0 : undefined}
            {...stylex.props(styles.identityName)}
          >
            {name}
          </span>
        </Tooltip>
      }
      sub={fileSubline({
        directory,
        range: readable && (moreBefore || moreAfter) ? fileRangeSummary(t, data) : undefined,
        statusLabel,
        rejectedJump,
      })}
      controls={
        modeSwitch ? (
          <FilePreviewMode ref={readingControlRef} mode={mode} onChange={setDisplayedMode} />
        ) : canOpenFromStart ? (
          <Button
            size="sm"
            onClick={(event) => {
              handoffFocus(event.currentTarget, scrollPort.current);
              openFromStart();
            }}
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
      {unsupported ? (
        <UnsupportedFile path={path} cwd={cwd} fileActions={fileActions} />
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
          error={readError}
        >
          {(items) => (
            <FileReadingBody
              file={items[0]!}
              path={path}
              cwd={cwd}
              targetLine={displayedViewer.intent.line}
              intent={displayedRead?.viewer.intent ?? null}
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
