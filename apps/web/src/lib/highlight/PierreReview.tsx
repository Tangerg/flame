import * as stylex from "@stylexjs/stylex";
import { useImperativeHandle, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  FileDiff,
  processFile,
  type CodeViewDiffItem,
  type FileDiffMetadata,
  type PostRenderPhase,
  type ScrollAnchor,
} from "@pierre/diffs";
import { CodeView, type CodeViewHandle, type CodeViewReactOptions } from "@pierre/diffs/react";
import {
  scrollReaderWithForeignSelection,
  scrollWithHorizontalArrow,
  selectAllInReader,
  useContentVisible,
  type DiffLineRange,
  type ReviewNotePlace,
  type ReviewSourceFile,
  type ReviewSourceProps,
} from "@flame/ui";
import { color, edge, room, surface } from "@flame/ui/tokens.stylex";
import { useCodeFontSize, useScheme } from "@/lib/appearance";
import { renderCodeFind } from "./CodeFind";
import { focusReader, readerStyles, useReaderRegion } from "./codeReader";
import { copyDiffSelection } from "./diffSelection";
import {
  CODE_RENDERING,
  codeRowHeight,
  DIFF_APPEARANCE,
  FIND_APPEARANCE,
} from "./pierreAppearance";
import {
  diffColumns,
  indexedCells,
  isDeletionColumn,
  isUnifiedColumn,
  rowIndexPair,
} from "./pierreMarkup";

const SEPARATOR_HEIGHT = 28;

const appearance = `${DIFF_APPEARANCE}
${FIND_APPEARANCE}
:host {
  --diffs-bg: ${room.ground};
  --diffs-line-height: var(--code-row);
  --diffs-annotation-bg: var(--diffs-bg);
  --diffs-bg-context-gutter-override: var(--diffs-bg);
  --diffs-bg-separator-override: ${surface.surfaceSecondary};
  background-color: var(--diffs-bg);
}
:is([data-selected-line], [data-subject]) {
  --diffs-computed-selected-line-bg: light-dark(
    color-mix(in lab, var(--diffs-computed-diff-line-bg) 91%, ${color.foreground}),
    color-mix(in lab, var(--diffs-computed-diff-line-bg) 88%, ${color.foreground})
  );
}
[data-column-number]:is([data-selected-line], [data-subject]) {
  color: ${color.foreground};
}
[data-column-number], [data-gutter-buffer] {
  padding-left: calc(2ch + ${edge.focusInset});
}
[data-separator=line-info-basic] {
  height: ${SEPARATOR_HEIGHT}px;
}
[data-line-annotation], [data-gutter-buffer=annotation] {
  --diffs-annotation-bg: var(--diffs-bg);
  --diffs-computed-selected-line-bg: var(--diffs-bg);
}
[data-utility-button] {
  margin-right: 0;
  color: ${surface.floor};
  background-color: ${color.foreground};
}
[data-column-number]:has([data-gutter-utility-slot]:not([style*=hidden])) [data-line-number-content] {
  visibility: hidden;
}`;

type Item = CodeViewDiffItem<string>;
type Viewer = CodeViewHandle<string, undefined>;

function parsePatch(file: ReviewSourceFile): FileDiffMetadata {
  const { path, previous, patch } = file;
  const identity = {
    name: path,
    prevName: previous?.path,
    type: changeType(file),
  };
  if (patch === undefined) {
    return {
      ...identity,
      hunks: [],
      splitLineCount: 0,
      unifiedLineCount: 0,
      isPartial: true,
      deletionLines: [],
      additionLines: [],
      deletionCharacterCount: 0,
      additionCharacterCount: 0,
    };
  }
  const parsed = processFile(patch, {
    cacheKey: `review:${patch}`,
    isGitDiff: true,
    throwOnError: true,
    disableLineMatching: true,
  });
  if (!parsed) throw new Error("Review patch produced no file");
  // The comparison identifies the file and its sides. One type change spans two Git headers.
  return { ...parsed, ...identity };
}

function changeType({ onlySide, previous, patch }: ReviewSourceFile): FileDiffMetadata["type"] {
  if (onlySide === "before") return "deleted";
  if (onlySide === "after") return "new";
  if (previous) return patch ? "rename-changed" : "rename-pure";
  return "change";
}

function sameNotes(
  left: readonly ReviewNotePlace[] = [],
  right: readonly ReviewNotePlace[] = [],
): boolean {
  return (
    left.length === right.length &&
    left.every(({ id, lines }, index) => {
      const other = right[index]!;
      return (
        id === other.id &&
        lines?.side === other.lines?.side &&
        lines?.start === other.lines?.start &&
        lines?.end === other.lines?.end
      );
    })
  );
}

// The view compares items by identity and version, so a file nobody touched
// must keep its item for its rendered lines to survive a refresh.
class ReviewItems {
  private entries = new Map<string, { file: ReviewSourceFile; item: Item }>();
  private version = 0;

  read(files: readonly ReviewSourceFile[]): Item[] {
    const entries = new Map(
      files.map((file) => {
        const previous = this.entries.get(file.path);
        const samePatch =
          previous !== undefined &&
          previous.file.patch === file.patch &&
          previous.file.onlySide === file.onlySide &&
          previous.file.previous?.path === file.previous?.path;
        if (
          samePatch &&
          previous.file.collapsed === file.collapsed &&
          sameNotes(previous.file.notes, file.notes)
        ) {
          return [file.path, { file, item: previous.item }];
        }
        const fileDiff = samePatch ? previous.item.fileDiff : parsePatch(file);
        const collapsed = file.collapsed || fileDiff.hunks.length === 0;
        const item: Item = {
          id: file.path,
          type: "diff",
          version: ++this.version,
          fileDiff,
          collapsed,
          // The view would render the notes of a folded file where nobody sees them,
          // and one that is to take the focus cannot do so there.
          annotations: collapsed
            ? undefined
            : file.notes?.map(({ id, lines }) => ({
                side: (lines ? lines.side === "before" : fileDiff.type === "deleted")
                  ? "deletions"
                  : "additions",
                lineNumber: lines?.end ?? 0,
                metadata: id,
              })),
        };
        return [file.path, { file, item }];
      }),
    );
    this.entries = entries;
    return [...entries.values()].map(({ item }) => item);
  }
}

type PickedRange = Parameters<
  NonNullable<CodeViewReactOptions<string, undefined>["onGutterUtilityClick"]>
>[0];

/** Where the lines that replaced a removed line start in the file as it is now. */
function replacedFrom(file: FileDiffMetadata, removed: number): number {
  for (const hunk of file.hunks) {
    for (const block of hunk.hunkContent) {
      if (block.type === "context") continue;
      const first = hunk.deletionStart + block.deletionLineIndex - hunk.deletionLineIndex;
      if (removed >= first && removed < first + block.deletions) {
        return hunk.additionStart + block.additionLineIndex - hunk.additionLineIndex;
      }
    }
  }
  throw new Error("review range starts outside the diff");
}

// A range names lines of one version. One dragged across both versions is about
// the file as it is now.
function pickedLines(
  file: FileDiffMetadata,
  { start, side = "additions", end, endSide = side }: PickedRange,
): DiffLineRange {
  if (side === endSide) {
    return {
      side: side === "deletions" ? "before" : "after",
      start: Math.min(start, end),
      end: Math.max(start, end),
    };
  }
  const [removed, kept] = side === "deletions" ? [start, end] : [end, start];
  const replaced = replacedFrom(file, removed);
  return replaced <= kept
    ? { side: "after", start: replaced, end: kept }
    : { side: "after", start: kept, end: Math.max(kept, replaced - 1) };
}

function markSubject(root: ParentNode, file: FileDiff<string>, lines: DiffLineRange | undefined) {
  const side = lines?.side === "before" ? "deletions" : "additions";
  const first = lines && file.getLineIndex(lines.start, side);
  const last = lines && file.getLineIndex(lines.end, side);
  for (const column of diffColumns(root)) {
    const layout = isUnifiedColumn(column) ? 0 : 1;
    const shown = layout === 0 || isDeletionColumn(column) === (side === "deletions");
    for (const cell of indexedCells(column)) {
      const row = Number(rowIndexPair(cell).split(",")[layout]);
      const marked = shown && first && last && row >= first[layout] && row <= last[layout];
      cell.toggleAttribute("data-subject", marked === true);
    }
  }
}

function overlaps(element: Element, region: Element): boolean {
  const { top, bottom } = element.getBoundingClientRect();
  const bounds = region.getBoundingClientRect();
  return top < bounds.bottom && bottom > bounds.top;
}

// The reader's keys act on the file pressed last while it is in view, or else on
// the one under the top edge.
function currentFile(viewer: Viewer, reader: Element, pressed: string | undefined) {
  const rendered = viewer.getInstance()?.getRenderedItems() ?? [];
  const anchor = viewer.captureScrollAnchor();
  const top = anchor && anchor.type !== "position" ? anchor.id : rendered[0]?.id;
  const item =
    rendered.find(({ id, element }) => id === pressed && overlaps(element, reader)) ??
    rendered.find(({ id }) => id === top);
  return item?.type === "diff" ? item : undefined;
}

export function PierreReview({
  ref,
  label,
  files,
  layout,
  wrapped = false,
  headerHeight,
  renderHeader,
  renderNote,
  subject,
  comment,
  initialPosition,
}: ReviewSourceProps) {
  const scheme = useScheme();
  const visible = useContentVisible();
  const rowHeight = codeRowHeight(useCodeFontSize());
  const [source] = useState(() => new ReviewItems());
  const [start] = useState(() => initialPosition?.()?.anchor as ScrollAnchor | undefined);
  const items = useMemo(() => source.read(files), [source, files]);
  const viewer = useRef<Viewer>(null);
  const reader = useRef<HTMLDivElement>(null);
  const place = useRef(start);
  const folding = useRef<string>(undefined);
  const pressed = useRef<string>(undefined);
  const select = useRef(comment?.select);
  useLayoutEffect(() => {
    select.current = comment?.select;
  });

  // Lines selected in the view hold its gutter control, so a selection lasts only
  // while lines are being picked. The lines under discussion carry a mark instead.
  const discussed = useRef(subject);
  useLayoutEffect(() => {
    discussed.current = subject;
    for (const { type, id, element, instance } of viewer.current
      ?.getInstance()
      ?.getRenderedItems() ?? []) {
      if (type === "diff" && element.shadowRoot) {
        markSubject(element.shadowRoot, instance, subject?.path === id ? subject.lines : undefined);
      }
    }
  }, [subject]);

  useImperativeHandle(
    ref,
    () => ({
      reveal(path, lines) {
        viewer.current?.scrollTo(
          lines
            ? {
                type: "line",
                id: path,
                lineNumber: lines.end,
                side: lines.side === "before" ? "deletions" : "additions",
                align: "center",
                behavior: "smooth-auto",
              }
            : { type: "item", id: path, align: "start", behavior: "smooth-auto" },
        );
      },
      showStart(path) {
        const view = viewer.current?.getInstance();
        if (!view) return;
        const start = (view.getTopForItem(path) ?? 0) - view.getScrollTop();
        if (start < 0 || start >= view.getHeight()) {
          view.scrollTo({ type: "item", id: path, align: "start", behavior: "instant" });
        }
      },
      // The view makes room for a part once its own observer has seen the size, and the
      // browser tells this younger one right after it.
      show(part) {
        const drawn = new ResizeObserver(() => {
          drawn.disconnect();
          part.scrollIntoView({ block: "nearest" });
        });
        drawn.observe(part);
      },
      focus: () => focusReader(reader.current),
      find: () => viewer.current?.openSearch({ mode: "find" }),
      position: () => ({ anchor: viewer.current?.captureScrollAnchor() }),
    }),
    [],
  );

  useReaderRegion(reader, label);

  // A pane that is hidden drops its view. The reader returns to the same line.
  useLayoutEffect(() => {
    const view = viewer.current;
    if (!visible || !view) return;
    if (place.current) view.scrollToAnchor(place.current);
    return () => {
      place.current = view.captureScrollAnchor();
    };
  }, [visible]);

  // Folding a file from its pinned header leaves that header under the pointer.
  // The cleanup reads the file at the top edge before the view takes new items.
  useLayoutEffect(() => {
    const view = viewer.current;
    const id = folding.current;
    if (view && id !== undefined && view.getItem(id)?.collapsed) {
      view.scrollTo({ type: "item", id, align: "start", behavior: "instant" });
    }
    return () => {
      const anchor = view?.captureScrollAnchor();
      folding.current =
        anchor?.type === "line" && !view?.getItem(anchor.id)?.collapsed ? anchor.id : undefined;
    };
  }, [items]);

  const commentable = visible && comment !== undefined;
  const options = useMemo<CodeViewReactOptions<string, undefined>>(
    () => ({
      ...CODE_RENDERING,
      themeType: scheme,
      diffStyle: layout,
      overflow: wrapped ? "wrap" : "scroll",
      stickyHeaders: true,
      hunkSeparators: "line-info-basic",
      parseDiffOptions: { disableLineMatching: true },
      layout: { paddingTop: 0, paddingBottom: 24, gap: 0 },
      itemMetrics: {
        lineHeight: rowHeight,
        diffHeaderHeight: headerHeight,
        hunkSeparatorHeight: SEPARATOR_HEIGHT,
      },
      unsafeCSS: appearance,
      enableGutterUtility: commentable,
      onGutterUtilityClick: commentable
        ? (
            range: PickedRange,
            { item }: { item: Item | { id: string; type: "file"; fileDiff?: undefined } },
          ) => {
            if (item.type === "diff") select.current?.(item.id, pickedLines(item.fileDiff, range));
          }
        : undefined,
      onLineSelected: () => viewer.current?.clearSelectedLines(),
      onPostRender: (
        node: HTMLElement,
        instance: unknown,
        phase: PostRenderPhase,
        { item }: { item: { id: string } },
      ) => {
        if (phase === "unmount" || !node.shadowRoot || !(instance instanceof FileDiff)) return;
        const lines = discussed.current?.path === item.id ? discussed.current.lines : undefined;
        markSubject(node.shadowRoot, instance, lines);
      },
    }),
    [scheme, layout, wrapped, rowHeight, headerHeight, commentable],
  );

  return (
    <div
      style={{ "--code-row": `${rowHeight}px` } as React.CSSProperties}
      {...stylex.props(readerStyles.frame)}
      onPointerDownCapture={({ target }) => {
        pressed.current = viewer.current
          ?.getInstance()
          ?.getRenderedItems()
          .find(({ element }) => element.contains(target as Node))?.id;
      }}
      onKeyDown={(event) => {
        const region = reader.current;
        if (!viewer.current || !region) return;
        const item = currentFile(viewer.current, region, pressed.current);
        const root = item?.element.shadowRoot;
        if (!item || !root) return;
        selectAllInReader(event, root);
        if (!wrapped) {
          scrollWithHorizontalArrow(
            event,
            (delta) => {
              item.instance.setCodeScrollLeft(item.instance.getCodeScrollLeft() + delta);
            },
            region,
          );
        }
        scrollReaderWithForeignSelection(event, "vertical", "local", region);
      }}
      onCopy={(event) => {
        for (const rendered of viewer.current?.getInstance()?.getRenderedItems() ?? []) {
          const root = rendered.element.shadowRoot;
          if (rendered.type === "diff" && root) {
            copyDiffSelection(event, root, rendered.item.fileDiff);
          }
        }
      }}
    >
      <CodeView<string>
        ref={viewer}
        containerRef={reader}
        className={stylex.props(readerStyles.reader).className}
        items={items}
        options={options}
        renderSearchPanel={renderCodeFind}
        renderCustomHeader={({ id }) => renderHeader(id)}
        renderAnnotation={(...[{ metadata }]) => renderNote?.(metadata)}
      />
    </div>
  );
}
