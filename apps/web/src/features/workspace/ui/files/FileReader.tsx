import * as stylex from "@stylexjs/stylex";
import { color, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import {
  use,
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ClipboardEventHandler,
  type FormEvent,
  type KeyboardEventHandler,
  type Ref,
  type RefObject,
} from "react";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { TextButton } from "@/ui/index";
import {
  Button,
  copyReaderSelection,
  isImeKey,
  quoteLineRangeProps,
  scrollReaderWithForeignSelection,
  scrollWithHorizontalArrow,
  selectAllInReader,
  vocab,
  Input,
  Popover,
} from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useActiveSessionId } from "@/features/agent/public/session";
import { WorkspaceFolderContext } from "@/features/workspace/public/fileBrowser";
import { fileQuoteSourceProps } from "@/features/workspace/public/fileReference";
import { useRendererTitle } from "@/features/plugins/public/renderers";
import { FileView } from "@/features/workspace/ui/files/FileView";
import { type WorkspaceFileContent } from "@/features/workspace/application/workspaceQueries";
import { type WorkspaceFileIntent } from "@/features/workspace/application/navigationState";
import { fileRendererCandidates } from "@/features/workspace/application/fileRenderer";
import { type FileReadPaging } from "@/features/workspace/ui/files/fileReadWindow";

function parseFileLineNumber(value: string): number | null {
  const text = value.trim();
  if (!/^[0-9\uFF10-\uFF19]+$/.test(text)) return null;
  const line = Number(text.normalize("NFKC"));
  return Number.isSafeInteger(line) && line > 0 ? line : null;
}

const styles = stylex.create({
  edge: { display: "flex", justifyContent: "center", paddingBlock: space.s1_5 },
  earlierEdge: {
    flexShrink: 0,
    backgroundColor: surface.canvas,
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  goto: {
    display: "flex",
    width: "220px",
    flexDirection: "column",
    gap: space.s2,
    padding: space.s2,
  },
  gotoError: { margin: 0, color: color.dangerSoftForeground, overflowWrap: "anywhere" },
  gotoField: { flexGrow: 1, flexBasis: "6rem", minWidth: 0 },
  gotoRow: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: space.s2 },
  preview: { display: "contents" },
});

type SourcePaging = FileReadPaging & { failed: boolean };

export function FilePageAction({
  edge,
  paging,
}: {
  edge: "earlier" | "later";
  paging: SourcePaging | undefined;
}) {
  const t = useT();
  if (!paging || paging[edge] <= 0) return null;
  const earlier = edge === "earlier";
  const requestedEdge = paging.fromEnd === earlier;
  return (
    <div {...stylex.props(styles.edge, earlier && styles.earlierEdge)}>
      {paging.pending && requestedEdge ? (
        <span aria-hidden="true" {...stylex.props(typeStep.uiMd, vocab.muted)}>
          {t("common.loading")}
        </span>
      ) : (
        <TextButton
          tone="accent"
          size="sm"
          disabled={paging.unavailable || (paging.failed && requestedEdge)}
          onClick={earlier ? paging.loadEarlier : paging.loadLater}
        >
          {t(earlier ? "file.loadEarlier" : "file.loadLater", { count: paging[edge] })}
        </TextButton>
      )}
    </div>
  );
}

// Set only while FileView presents the source, including as a renderer's fallback;
// rendered content keeps the browser's formatted copy and editable fields stay native.
export function useFileReaderInput(
  content: string | undefined,
  displayed: RefObject<HTMLDivElement | null>,
  source: RefObject<HTMLDivElement | null>,
) {
  const selectionContentRef = useRef<Element | null>(null);
  const sourceScrollRef = useRef<HTMLElement | null>(null);
  const onKeyDown: KeyboardEventHandler<HTMLDivElement> = (event) => {
    const sourceView = source.current;
    const sourceContent = sourceView ? selectionContentRef.current : null;
    const selectable = sourceContent ?? sourceView ?? displayed.current;
    if (selectable) selectAllInReader(event, selectable);
    const sourceScroll = sourceView ? sourceScrollRef.current : null;
    if (
      (event.key === "ArrowLeft" || event.key === "ArrowRight") &&
      event.cancelable &&
      !isImeKey(event.nativeEvent) &&
      sourceScroll &&
      sourceScroll.scrollWidth > sourceScroll.clientWidth
    ) {
      // The named viewport holds focus while Pierre's raw column pans.
      scrollWithHorizontalArrow(event, (delta) => {
        sourceScroll.scrollBy({ left: delta, behavior: "instant" });
      });
    }
    scrollReaderWithForeignSelection(event, "both");
  };
  const onCopy: ClipboardEventHandler<HTMLDivElement> = (event) => {
    if (source.current && content !== undefined)
      copyReaderSelection(event, content, source.current);
  };
  return { source, selectionContentRef, sourceScrollRef, displayed, onKeyDown, onCopy };
}

// A reading control (retry, mode switch, rendered preview) can retire while the
// same page stays visible; focus it held returns to the reader, not the body.
export function useRetiringControlFocus(reader: RefObject<HTMLDivElement | null>, active: boolean) {
  const retiredFocusRoot = useRef<HTMLDivElement>(null);
  const controlRef = useCallback((root: HTMLDivElement | null) => {
    if (!root) return;
    if (retiredFocusRoot.current === root) retiredFocusRoot.current = null;
    return () => {
      // The retiring subtree still contains the focus owner before React removes it.
      if (root.contains(root.ownerDocument.activeElement)) retiredFocusRoot.current = root;
    };
  }, []);
  useLayoutEffect(() => {
    const root = retiredFocusRoot.current;
    if (!root) return;
    retiredFocusRoot.current = null;
    const port = reader.current;
    if (
      active &&
      !root.isConnected &&
      port?.isConnected &&
      port.ownerDocument.activeElement === port.ownerDocument.body
    ) {
      port.focus({ preventScroll: true });
    }
  });
  return controlRef;
}

export function FileReadingBody({
  file,
  path,
  cwd,
  targetLine,
  intent,
  shouldCenterTarget,
  reader: { source, selectionContentRef, sourceScrollRef, displayed },
  renderer,
  previewRef,
  paging,
}: {
  file: WorkspaceFileContent;
  path: string;
  cwd: string | undefined;
  targetLine: number;
  intent: WorkspaceFileIntent | null;
  shouldCenterTarget: () => boolean;
  reader: Omit<ReturnType<typeof useFileReaderInput>, "onKeyDown" | "onCopy">;
  renderer: ReturnType<typeof fileRendererCandidates>[number] | undefined;
  previewRef: Ref<HTMLDivElement>;
  paging: SourcePaging | undefined;
}) {
  const titleFor = useRendererTitle();
  const sessionId = useActiveSessionId();
  const folderVisit = use(WorkspaceFolderContext);
  const { version } = file;
  const quoteSessionId = folderVisit ? undefined : sessionId;
  const recorded = (
    <FileView
      ref={source}
      selectionContentRef={selectionContentRef}
      sourceScrollRef={sourceScrollRef}
      path={path}
      content={file.content}
      version={version}
      sessionId={quoteSessionId}
      startLine={file.startLine}
      endLine={file.endLine}
      targetLine={targetLine}
      intent={intent}
      shouldCenterTarget={shouldCenterTarget}
    />
  );
  const Renderer = renderer?.component;
  const previewQuote = Renderer
    ? {
        ...fileQuoteSourceProps(path, version, quoteSessionId),
        ...quoteLineRangeProps(file.startLine, file.endLine),
      }
    : undefined;
  return (
    <div ref={displayed} {...previewQuote}>
      {renderer && Renderer ? (
        <div ref={previewRef} {...stylex.props(styles.preview)}>
          <PluginBoundary
            key={renderer.id}
            plugin={renderer.id}
            label={titleFor(renderer)}
            fallback={recorded}
          >
            <Renderer
              source={file.source}
              cwd={cwd}
              path={path}
              content={file.content}
              startLine={file.startLine}
              totalLines={file.endLine}
              truncated={file.truncated}
              fallback={recorded}
            />
          </PluginBoundary>
        </div>
      ) : (
        recorded
      )}
      <FilePageAction edge="later" paging={paging} />
    </div>
  );
}

export function GoToLine({ onGo }: { onGo: (line: number) => void }) {
  const t = useT();
  const errorId = useId();
  const field = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState("");
  const [attempted, setAttempted] = useState(false);
  const line = parseFileLineNumber(value);
  const invalid = attempted && line === null;
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (line === null) {
      setAttempted(true);
      field.current?.focus();
      return;
    }
    onGo(line);
    setOpen(false);
    setValue("");
    setAttempted(false);
  };
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <Button variant="ghost" size="sm">
        {t("file.goToLine")}
      </Button>
      <Popover.Content placement="bottom end">
        <Popover.Dialog>
          <form onSubmit={submit} {...stylex.props(styles.goto)}>
            <div {...stylex.props(styles.gotoRow)}>
              <Input
                ref={field}
                inputMode="numeric"
                aria-label={t("file.goToLine")}
                aria-describedby={invalid ? errorId : undefined}
                placeholder={t("file.goToLine.placeholder")}
                value={value}
                onChange={(event) => setValue(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key !== "Enter") return;
                  // Implicit submission would bypass the IME guard, so Enter always routes here.
                  event.preventDefault();
                  if (!isImeKey(event.nativeEvent)) event.currentTarget.form?.requestSubmit();
                }}
                aria-invalid={invalid || undefined}
                {...stylex.props(styles.gotoField)}
              />
              <Button type="submit" variant="primary">
                {t("file.goToLine.submit")}
              </Button>
            </div>
            {invalid && (
              <p id={errorId} {...stylex.props(typeStep.uiSm, styles.gotoError)}>
                {t("file.goToLine.invalid")}
              </p>
            )}
          </form>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
