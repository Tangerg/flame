import * as stylex from "@stylexjs/stylex";
import {
  use,
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  type ComponentType,
  type ReactNode,
} from "react";
import {
  Alert,
  Button,
  EmptyState,
  isFindKey,
  Panel,
  quoteLineRangeProps,
  scrollReaderWithForeignSelection,
  selectAllInReader,
  useContentVisible,
  SkeletonList,
} from "@flame/ui";
import { color, layout, space, surface, type } from "@flame/ui/tokens.stylex";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import {
  useActiveSessionId,
  type ActiveSessionWorkspaceSelection,
} from "@/features/agent/public/session";
import { useRendererChoice, useRendererTitle } from "@/features/plugins/public/renderers";
import { fileRendererCandidates } from "@/features/workspace/application/fileRenderer";
import {
  type WorkspaceFilePlace,
  type WorkspaceFileViewer,
} from "@/features/workspace/application/navigationState";
import {
  fileBrowserCompanionAttribute,
  WorkspaceFolderContext,
} from "@/features/workspace/public/fileBrowser";
import { fileQuoteSourceProps } from "@/features/workspace/public/fileReference";
import {
  WORKSPACE_FILE_RENDERER,
  type WorkspaceFileRendererProps,
} from "@/features/workspace/public/views";
import { FileToolbar } from "@/features/workspace/ui/files/FileToolbar";
import { useFileRead } from "@/features/workspace/ui/files/useFileRead";
import { fileKind } from "@/lib/fileKind";
import { fileRangeText } from "@/lib/format";
import { useReaderArrival } from "@/lib/highlight/codeReader";
import { PierreReader, type SourceReader } from "@/lib/highlight/PierreReader";
import { useT } from "@/lib/i18n/index";
import { fileExtension, workspaceFilePath } from "@/lib/path";
import { iconGlyph } from "@/ui/icons/index";
import { DataError, fileIconName, ScrollArea, TextButton } from "@/ui/index";

const styles = stylex.create({
  notices: {
    display: "grid",
    gap: layout.controlGap,
    paddingInline: layout.compactGutter,
    paddingBlockEnd: { default: layout.controlGap, ":empty": 0 },
  },
  reading: { position: "relative", display: "flex", flex: 1, minHeight: 0, minWidth: 0 },
  document: { flex: 1, minWidth: 0 },
  // A renderer can put the source anywhere in its page, and the source needs all of the room.
  instead: { position: "absolute", inset: 0, display: "flex", backgroundColor: surface.canvas },
  part: {
    display: "flex",
    alignItems: "center",
    gap: space.s4,
    flexShrink: 0,
    paddingInline: layout.edgeGutter,
    paddingBlock: space.s2,
    color: color.muted,
  },
});

/** The page takes the keys as it appears, unless they are in use somewhere else. */
function takesFocus(page: HTMLElement): boolean {
  const active = page.ownerDocument.activeElement;
  if (!active || active.contains(page)) return true;
  // A row that was clicked has done its part. One opened by key is where the reader goes on from.
  return Boolean(
    active.closest(`[${fileBrowserCompanionAttribute}]`) && !active.matches(":focus-visible"),
  );
}

/** A document grows while it is drawn, so its place is taken once it is long enough. */
function useDocumentPlace(place: WorkspaceFilePlace) {
  const visible = useContentVisible();
  const port = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const host = port.current;
    const top = place.rendered;
    if (!visible || !host || !top) return;
    const observer = new ResizeObserver(() => {
      if (host.scrollHeight - host.clientHeight < top) return;
      observer.disconnect();
      host.scrollTop = top;
    });
    observer.observe(host.firstElementChild!);
    return () => observer.disconnect();
  }, [visible, place]);
  const onScroll = () => {
    if (visible && port.current) place.rendered = port.current.scrollTop;
  };
  return { port, onScroll };
}

function RenderedDocument({
  file,
  component: Renderer,
  boundary,
  place,
  quote,
}: {
  file: WorkspaceFileRendererProps;
  component: ComponentType<WorkspaceFileRendererProps>;
  boundary: { plugin: string; label: string };
  place: WorkspaceFilePlace;
  quote: Record<string, string | number>;
}) {
  const { port, onScroll } = useDocumentPlace(place);
  useReaderArrival(port, takesFocus);
  return (
    <ScrollArea
      ref={port}
      tabIndex={0}
      role="region"
      aria-label={file.path}
      onScroll={onScroll}
      onKeyDown={(event) => {
        selectAllInReader(event);
        scrollReaderWithForeignSelection(event, "vertical");
      }}
      className={stylex.props(styles.document).className}
    >
      <div {...quote}>
        <PluginBoundary {...boundary} fallback={file.fallback}>
          <Renderer {...file} />
        </PluginBoundary>
      </div>
    </ScrollArea>
  );
}

export function FilePreview({
  workspace,
  viewer,
  navigation,
  onOpen,
  onReveal,
}: {
  workspace: ActiveSessionWorkspaceSelection;
  viewer: WorkspaceFileViewer;
  navigation: ReactNode;
  onOpen?: () => void;
  onReveal?: () => void;
}) {
  const t = useT();
  const folder = use(WorkspaceFolderContext);
  const sessionId = useActiveSessionId();
  const titleFor = useRendererTitle();
  const { path, expectedSha256 } = viewer.intent;
  const read = useFileRead(workspace, viewer, folder?.id);
  const { cwd, file, error } = read;

  const extension = fileExtension(path);
  const renderers = useExtensionPoint(WORKSPACE_FILE_RENDERER);
  const { renderer, control } = useRendererChoice(
    "file",
    extension,
    fileRendererCandidates(renderers, extension),
  );
  const whole = file?.startLine === 1 && !file.moreAfter && file.content !== "";
  const mode = viewer.mode ?? (viewer.intent.line > 0 ? "source" : "rendered");
  const rendered = whole && renderer !== undefined && mode === "rendered";

  const reader = useRef<SourceReader>(null);
  const finding = useRef(false);
  // Finding shows the source first, which has to be drawn before it can be searched.
  const attachReader = useCallback((next: SourceReader | null) => {
    reader.current = next;
    if (!next || !finding.current) return;
    finding.current = false;
    next.find();
  }, []);
  const find = () => {
    if (!rendered) return reader.current?.find();
    finding.current = true;
    read.showAs("source");
  };

  const lines = useMemo(
    () => file && { start: file.startLine, end: file.endLine },
    [file?.startLine, file?.endLine],
  );
  const quote = file && fileQuoteSourceProps(path, file.version, folder ? undefined : sessionId);
  const source = file && lines && quote && file.content !== "" && (
    <PierreReader
      key={path}
      ref={attachReader}
      path={path}
      source={file.content}
      sourceKey={file.version.sha256}
      lines={lines}
      target={read.target}
      place={viewer.place}
      quote={quote}
      takesFocus={takesFocus}
    />
  );

  const body = () => {
    if (read.unsupported)
      return (
        <EmptyState
          icon={iconGlyph(fileIconName(path))}
          title={t(
            fileKind(path) === "image" ? "file.unsupported.image" : "file.unsupported.binary",
          )}
          action={
            onOpen && (
              <Button onClick={onOpen} variant="tertiary" size="sm">
                {t("file.open")}
              </Button>
            )
          }
        />
      );
    if (read.loading)
      return <SkeletonList count={12} variant="label" label={t("common.loading")} />;
    if (!file)
      return (
        error != null && (
          <DataError
            failure={error}
            onRetry={read.retry}
            title={t("file.error.title")}
            sub={t("file.error.sub")}
          />
        )
      );
    if (!source) return <EmptyState icon={iconGlyph(fileIconName(path))} title={t("file.empty")} />;
    return (
      <div {...stylex.props(styles.reading)}>
        {rendered ? (
          <RenderedDocument
            key={`${renderer.id}:${path}`}
            component={renderer.component}
            boundary={{ plugin: renderer.id, label: titleFor(renderer) }}
            place={viewer.place}
            quote={{ ...quote, ...quoteLineRangeProps(file.startLine, file.endLine) }}
            file={{
              source: file.source,
              cwd,
              path,
              content: file.content,
              startLine: file.startLine,
              totalLines: file.endLine,
              fallback: <div {...stylex.props(styles.instead)}>{source}</div>,
            }}
          />
        ) : (
          source
        )}
      </div>
    );
  };

  const settled = file && !read.refreshing && error == null;
  return (
    <Panel
      label={path}
      edgeToEdge
      onKeyDown={(event) => {
        if (event.defaultPrevented || !source || !isFindKey(event.nativeEvent)) return;
        event.preventDefault();
        find();
      }}
      controls={
        <FileToolbar
          key={path}
          path={workspaceFilePath(cwd, path)}
          copiedPath={path}
          navigation={navigation}
          mode={
            whole && renderer ? { value: mode, onChange: (next) => read.showAs(next) } : undefined
          }
          renderer={whole && control}
          text={lines && source ? { lines, onFind: find, onGoToLine: read.goToLine } : undefined}
          onOpen={onOpen}
          onReveal={onReveal}
          onReturnFocus={() => reader.current?.focus()}
        />
      }
    >
      <div {...stylex.props(styles.notices)}>
        {file && error != null && !read.unsupported && !read.refreshing && (
          <Alert status="danger">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Title>{t("file.readRefreshError.title")}</Alert.Title>
              <Alert.Description>{t("file.readRefreshError.sub")}</Alert.Description>
            </Alert.Content>
            <Button size="sm" variant="tertiary" onClick={read.retry}>
              {t("common.retry")}
            </Button>
          </Alert>
        )}
        {settled && expectedSha256 !== undefined && file.version.sha256 !== expectedSha256 && (
          <Alert status="warning">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>{t("file.quote.versionChanged")}</Alert.Description>
            </Alert.Content>
          </Alert>
        )}
      </div>
      {body()}
      {file && !read.unsupported && (file.startLine > 1 || file.moreAfter) && (
        <div {...stylex.props(styles.part, type.uiSm)}>
          <span>{fileRangeText(t, file)}</span>
          {file.startLine > 1 && (
            <TextButton onClick={() => read.openPart()}>{t("file.part.start")}</TextButton>
          )}
          {file.moreAfter && (
            <TextButton onClick={() => read.openPart(file.endLine + 1)}>
              {t("file.part.next")}
            </TextButton>
          )}
        </div>
      )}
    </Panel>
  );
}
