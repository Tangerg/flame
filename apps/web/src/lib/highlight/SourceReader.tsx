import * as stylex from "@stylexjs/stylex";
import {
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type Ref,
} from "react";
import type { CodeViewFileItem, PostRenderPhase, ScrollAnchor } from "@pierre/diffs";
import { CodeView, type CodeViewHandle, type CodeViewReactOptions } from "@pierre/diffs/react";
import {
  scrollReaderWithForeignSelection,
  scrollWithHorizontalArrow,
  selectAllInReader,
  useCodeWrap,
  useContentVisible,
} from "@flame/ui";
import { color, edge, room, surface } from "@flame/ui/tokens.stylex";
import { useCodeFontSize, useScheme } from "@/lib/appearance";
import { renderCodeFind } from "./CodeFind";
import { focusReader, readerStyles, useReaderArrival, useReaderRegion } from "./codeReader";
import {
  CODE_RENDERING,
  codeRowHeight,
  FIND_APPEARANCE,
  PIERRE_APPEARANCE,
} from "./pierreAppearance";
import { columnContent, fileCodeColumn, numberLines } from "./pierreMarkup";
import { SourceSelection } from "./sourceSelection";

const appearance = `${PIERRE_APPEARANCE}
${FIND_APPEARANCE}
:host {
  --diffs-bg: transparent;
  --diffs-line-height: var(--code-row);
  --diffs-fg-number-override: ${color.muted};
  background-color: transparent;
}
[data-gutter] {
  background-color: ${room.ground};
  background-image: ${surface.texture};
}
[data-column-number] {
  padding-left: calc(2ch + ${edge.focusInset});
}
[data-selected-line] {
  --diffs-computed-selected-line-bg: ${surface.selected};
}
[data-column-number][data-selected-line] {
  color: ${color.foreground};
}`;

export interface LineRange {
  readonly start: number;
  readonly end: number;
}

export interface SourceReaderHandle {
  focus(): void;
  find(): void;
}

let revision = 0;

/** One content of a file. The view draws an item again once its version is another. */
function fileItem(
  path: string,
  contents: string,
  sourceKey: string,
  firstLine: number,
): CodeViewFileItem {
  revision += 1;
  return {
    id: path,
    type: "file",
    version: revision,
    file: { name: path, contents, cacheKey: JSON.stringify([path, sourceKey, firstLine]) },
  };
}

/** Reads one file. It draws only the lines near the view, so its length does not matter. */
export function SourceReader({
  ref,
  path,
  source,
  sourceKey,
  lines,
  target,
  place,
  quote,
  takesFocus,
}: {
  ref?: Ref<SourceReaderHandle>;
  path: string;
  source: string;
  /** Tells one content of the file from another. */
  sourceKey: string;
  /** The numbers that the first and last line of the source have in the file. */
  lines: LineRange;
  target: LineRange | undefined;
  /** A new place goes to the target. A known one returns to where it was left. */
  place: { source?: { readonly firstLine: number; readonly anchor: unknown } };
  /** Says where quoted text came from. */
  quote: Record<string, string>;
  takesFocus?(page: HTMLElement): boolean;
}) {
  const scheme = useScheme();
  const visible = useContentVisible();
  const wrapped = useCodeWrap();
  const rowHeight = codeRowHeight(useCodeFontSize());
  const frame = useRef<HTMLDivElement>(null);
  const viewer = useRef<CodeViewHandle<undefined, undefined>>(null);
  const reader = useRef<HTMLDivElement>(null);
  const { start: firstLine, end: lastLine } = lines;
  const items = useMemo(
    () => [fileItem(path, source, sourceKey, firstLine)],
    [path, source, sourceKey, firstLine],
  );

  const [selection] = useState(() => new SourceSelection());
  useLayoutEffect(() => selection.connect(frame.current!), [selection]);
  useLayoutEffect(() => selection.opened(source, firstLine), [selection, source, firstLine]);
  useReaderRegion(reader, path);
  useReaderArrival(reader, takesFocus);

  useImperativeHandle(
    ref,
    () => ({
      focus: () => focusReader(reader.current),
      find: () => viewer.current?.openSearch({ mode: "find" }),
    }),
    [],
  );

  // A pane that is hidden drops its lines, so the place is kept and returned to.
  const arrived = useRef(false);
  const goal = useRef(target);
  useLayoutEffect(() => {
    goal.current = target;
  });
  useLayoutEffect(() => {
    const view = viewer.current;
    if (!visible || !view) return;
    if (place.source?.firstLine === firstLine) {
      view.scrollToAnchor(place.source.anchor as ScrollAnchor);
    } else if (goal.current) {
      view.scrollTo({
        type: "line",
        id: path,
        lineNumber: goal.current.start - firstLine + 1,
        align: "center",
        behavior: arrived.current ? "smooth-auto" : "instant",
      });
    } else {
      view.scrollTo({ type: "position", position: 0, behavior: "instant" });
    }
    arrived.current = true;
    return () => {
      const anchor = view.captureScrollAnchor();
      if (anchor) place.source = { firstLine, anchor };
    };
  }, [visible, place, path, firstLine]);

  const selectedLines = useMemo(
    () =>
      target
        ? {
            id: path,
            range: { start: target.start - firstLine + 1, end: target.end - firstLine + 1 },
          }
        : null,
    [path, firstLine, target],
  );

  const options = useMemo<CodeViewReactOptions<undefined, undefined>>(
    () => ({
      ...CODE_RENDERING,
      themeType: scheme,
      overflow: wrapped ? "wrap" : "scroll",
      disableFileHeader: true,
      layout: { paddingTop: 0, paddingBottom: 24, gap: 0 },
      itemMetrics: { lineHeight: rowHeight },
      unsafeCSS: appearance,
      onPostRender: (node: HTMLElement, _instance: unknown, phase: PostRenderPhase) => {
        const root = node.shadowRoot;
        const code = root && phase !== "unmount" ? fileCodeColumn(root) : null;
        if (!root || !code) return;
        if (firstLine > 1) numberLines(code, { start: firstLine, end: lastLine });
        selection.rendered(root);
      },
    }),
    [scheme, wrapped, rowHeight, firstLine, lastLine, selection],
  );

  return (
    <div
      ref={frame}
      {...quote}
      style={{ "--code-row": `${rowHeight}px` } as CSSProperties}
      {...stylex.props(readerStyles.frame)}
      onKeyDown={(event) => {
        const region = reader.current;
        const drawn = viewer.current?.getInstance()?.getRenderedItems()[0];
        const code = drawn?.element.shadowRoot && fileCodeColumn(drawn.element.shadowRoot);
        const content = code && columnContent(code);
        if (!region || !content || event.defaultPrevented) return;
        selectAllInReader(event, content);
        if (event.defaultPrevented) {
          selection.selectAll();
          return;
        }
        if (!wrapped) {
          scrollWithHorizontalArrow(
            event,
            (delta) => drawn.instance.setCodeScrollLeft(drawn.instance.getCodeScrollLeft() + delta),
            region,
          );
        }
        scrollReaderWithForeignSelection(event, "vertical", "local", region);
      }}
      onCopy={(event) => selection.copy(event)}
    >
      <CodeView
        ref={viewer}
        containerRef={reader}
        className={stylex.props(readerStyles.reader).className}
        items={items}
        options={options}
        selectedLines={selectedLines}
        renderSearchPanel={renderCodeFind}
      />
    </div>
  );
}
