import * as stylex from "@stylexjs/stylex";
import { Component, useCallback, useMemo, useRef, type RefObject } from "react";
import {
  processFile,
  type FileDiff as DiffRenderer,
  type FileDiffMetadata,
  type PostRenderPhase,
} from "@pierre/diffs";
import { FileDiff, useWorkerPool, type FileDiffOptions } from "@pierre/diffs/react";
import {
  ScrollRegion,
  scrollReaderWithLocalArrow,
  scrollWithHorizontalArrow,
  selectAllInReader,
  useContentVisible,
  type DiffSourceProps,
  closestPanelBody,
} from "@flame/ui";
import { useScheme } from "@/lib/appearance";
import { copyDiffSelection, selectedDiffRange } from "./diffSelection";
import { CODE_RENDERING, DIFF_APPEARANCE } from "./pierreAppearance";
import { diffColumns, indexedLine, indexedLines, rowIndexPair } from "./pierreMarkup";
import { radius } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  frame: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    flex: "1 1 auto",
    minWidth: 0,
    minHeight: 0,
    // Changed lines reach the edge and would cover the reader's own outline.
    ":has(> :focus-visible)": {
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        zIndex: 5,
        borderRadius: radius.xs,
        outline: "var(--focus-ring)",
        outlineOffset: "var(--focus-inset-offset)",
        pointerEvents: "none",
      },
    },
  },
  reader: {
    paddingBlock: 0,
    outline: "none",
    "--diffs-gap-block": "0px",
    "--diffs-overflow-override": "auto",
  },
});

const appearance = `${DIFF_APPEARANCE}
:host { --diffs-bg: var(--code-face, var(--color-canvas)); }
[data-separator=line-info-basic] {
  block-size: 1lh;
}`;

interface PresentedDiff {
  node: ShadowRoot;
  file: FileDiffMetadata;
  renderer: DiffRenderer;
}

interface DiffLineAnchor {
  viewport: HTMLElement;
  index: string;
  offset: number;
}

function firstVisibleLine(
  root: ShadowRoot,
  viewport: HTMLElement,
  preferredIndex: string | undefined,
): DiffLineAnchor | null {
  const top = viewport.getBoundingClientRect().top + viewport.clientTop;
  const bottom = top + viewport.clientHeight;
  let first: DiffLineAnchor | null = null;
  for (const column of diffColumns(root)) {
    for (const line of indexedLines(column)) {
      const bounds = line.getBoundingClientRect();
      if (bounds.top >= bottom) break;
      if (Math.min(bounds.bottom, bottom) - Math.max(bounds.top, top) < 1) continue;

      // Pierre stamps the same unified,split index pair in both layouts. Paired
      // cells share the second index but have distinct unified indices.
      const index = rowIndexPair(line);
      const offset = bounds.top - top;
      const paired = first && index.split(",")[1] === first.index.split(",")[1];
      if (
        !first ||
        (paired
          ? index === preferredIndex ||
            (first.index !== preferredIndex && column.hasAttribute("data-additions"))
          : offset < first.offset)
      ) {
        first = { viewport, index, offset };
      }
      break;
    }
  }
  return first;
}

interface DiffPresentationProps {
  file: FileDiffMetadata;
  options: FileDiffOptions<undefined, undefined>;
  visible: boolean;
  presented: RefObject<PresentedDiff | null>;
}

function lineLayoutChanged(previous: DiffPresentationProps, current: DiffPresentationProps) {
  return (
    previous.options.diffStyle !== current.options.diffStyle ||
    previous.options.overflow !== current.options.overflow
  );
}

class DiffPresentation extends Component<DiffPresentationProps, unknown, DiffLineAnchor | null> {
  private preferredIndex?: string;

  // React captures before FileDiff's child layout effect reflows its lines.
  override getSnapshotBeforeUpdate(previous: DiffPresentationProps): DiffLineAnchor | null {
    const { file, presented, visible } = this.props;
    const current = presented.current;
    if (
      !visible ||
      !previous.visible ||
      file !== previous.file ||
      !lineLayoutChanged(previous, this.props) ||
      current?.file !== file
    ) {
      return null;
    }
    const viewport = closestPanelBody(current.node.host);
    return viewport?.isConnected && viewport.clientHeight > 0 && viewport.scrollTop > 0
      ? firstVisibleLine(current.node, viewport, this.preferredIndex)
      : null;
  }

  override componentDidUpdate(
    previous: DiffPresentationProps,
    _state: unknown,
    anchor: DiffLineAnchor | null,
  ) {
    const { file, options, presented, visible } = this.props;
    if (!visible || file !== previous.file || lineLayoutChanged(previous, this.props)) {
      this.preferredIndex = undefined;
    }
    const current = presented.current;
    if (!anchor || current?.file !== file || !anchor.viewport.contains(current.node.host)) return;

    const { viewport, index, offset } = anchor;
    const line = indexedLine(current.node, index);
    const bounds = line?.getBoundingClientRect();
    if (!bounds?.height) return;
    const top = viewport.getBoundingClientRect().top + viewport.clientTop;
    const unwrapping = previous.options.overflow === "wrap" && options.overflow === "scroll";
    const visibleOffset =
      unwrapping && offset + bounds.height <= 0
        ? 0
        : Math.max(1 - bounds.height, Math.min(offset, viewport.clientHeight - 1));
    const lineTop = viewport.scrollTop + bounds.top - top;
    // A fractional tail of the preceding row would take over the next capture.
    viewport.scrollTo({
      top: Math.abs(visibleOffset) < 1 ? Math.ceil(lineTop) : Math.round(lineTop - visibleOffset),
      behavior: "instant",
    });
    if (options.diffStyle === "split") this.preferredIndex = index;
  }

  override render() {
    return <FileDiff fileDiff={this.props.file} options={this.props.options} />;
  }
}

export function PierreDiff({
  patch,
  layout,
  label,
  wrapped = false,
  excerpt = false,
}: DiffSourceProps) {
  const pool = useWorkerPool();
  if (!pool) throw new Error("diff rendering requires its shared worker pool");
  const scheme = useScheme();
  const visible = useContentVisible();
  const file = useMemo(() => {
    const parsed = processFile(patch, {
      cacheKey: JSON.stringify(["diff", patch]),
      isGitDiff: true,
      throwOnError: true,
      disableLineMatching: true,
    });
    if (!parsed) throw new Error("diff patch produced no file");
    return parsed;
  }, [patch]);
  // The public post-render handle binds selection to this renderer's root and retires with it.
  const root = useRef<PresentedDiff | null>(null);
  const rendered = useCallback(
    (node: HTMLElement, renderer: DiffRenderer, phase: PostRenderPhase) => {
      if (phase !== "unmount" && node.shadowRoot) {
        root.current = { node: node.shadowRoot, file, renderer };
      } else if (root.current?.node === node.shadowRoot) {
        root.current = null;
      }
    },
    [file],
  );
  const options = useMemo<FileDiffOptions<undefined, undefined>>(
    () => ({
      ...CODE_RENDERING,
      themeType: scheme,
      diffStyle: layout,
      overflow: wrapped ? "wrap" : "scroll",
      disableFileHeader: true,
      disableLineNumbers: excerpt,
      hunkSeparators: "line-info-basic",
      parseDiffOptions: { disableLineMatching: true },
      unsafeCSS: appearance,
      onPostRender: rendered,
    }),
    [scheme, layout, wrapped, excerpt, rendered],
  );
  return (
    <div {...stylex.props(styles.frame)}>
      <ScrollRegion
        label={label}
        styles={styles.reader}
        onKeyDown={(event) => {
          if (!visible) return;
          const presented = root.current;
          selectAllInReader(event, presented?.node ?? event.currentTarget);
          const renderer = presented?.renderer;
          if (!wrapped && renderer) {
            scrollWithHorizontalArrow(event, (delta) => {
              renderer.setCodeScrollLeft(renderer.getCodeScrollLeft() + delta);
            });
          }
          if (
            (event.key === "ArrowUp" || event.key === "ArrowDown") &&
            (!presented || !selectedDiffRange(presented.node))
          ) {
            scrollReaderWithLocalArrow(event, "nearest");
          }
        }}
        onCopy={(event) => {
          if (visible && root.current) {
            copyDiffSelection(event, root.current.node, root.current.file);
          }
        }}
      >
        <DiffPresentation file={file} options={options} visible={visible} presented={root} />
      </ScrollRegion>
    </div>
  );
}
