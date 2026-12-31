import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  Fragment,
  use,
  useImperativeHandle,
  useMemo,
  useRef,
  type ComponentType,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { ScrollRegion } from "../basic/scroll-region";

export interface CodeSourceProps {
  source: string;
  language: string;
  /** The numbers of its first and last line. Without them no line is numbered. */
  lineRange?: { start: number; end: number };
  wrapped?: boolean;
  selectionContentRef?: RefObject<Element | null>;
  onContentRendered?(host: Element, content: Element | null): void;
}

export interface DiffLineRange {
  side: "before" | "after";
  start: number;
  end: number;
}

export interface DiffSourceProps {
  patch: string;
  layout: "unified" | "split";
  label: string;
  wrapped?: boolean;
  /** The patch holds text out of its file, so it has no line numbers to show. */
  excerpt?: boolean;
}

export interface ReviewNotePlace {
  id: string;
  /** Without lines the note sits above the first line of its file. */
  lines?: DiffLineRange;
}

export interface ReviewSourceFile {
  /** Tells the file apart from the others in the review. */
  path: string;
  /** Where a renamed file came from. */
  previous?: { path: string; label: string };
  /** A deletion has only the before side, an addition only the after side. */
  onlySide?: DiffLineRange["side"];
  /** A Git file patch. Without one the file shows its header alone. */
  patch?: string;
  collapsed?: boolean;
  notes?: readonly ReviewNotePlace[];
}

/** A place in a review. Only the renderer that reported it can return to it. */
export interface ReviewPosition {
  readonly anchor: unknown;
}

export interface ReviewReader {
  /** Brings a file to the top edge, or lines of it into the middle. */
  reveal(path: string, lines?: DiffLineRange): void;
  /** Goes to where a file starts at once, unless that is in view. */
  showStart(path: string): void;
  focus(): void;
  /** Opens a search of the text in the review. */
  find?(): void;
  position(): ReviewPosition | undefined;
}

export interface ReviewSourceProps {
  ref?: Ref<ReviewReader>;
  label: string;
  files: readonly ReviewSourceFile[];
  layout: DiffSourceProps["layout"];
  wrapped?: boolean;
  /** Every header has this height in pixels, so files out of view can be placed. */
  headerHeight: number;
  renderHeader(path: string): ReactNode;
  renderNote?(id: string): ReactNode;
  /** The lines a note is being written about. */
  subject?: { path: string; lines: DiffLineRange };
  comment?: { label: string; select(path: string, lines: DiffLineRange): void };
  /** Where reading starts, asked once as the review appears. */
  initialPosition?(): ReviewPosition | undefined;
}

export type CodeSourceComponent = ComponentType<CodeSourceProps>;
export type DiffSourceComponent = ComponentType<DiffSourceProps>;
export type ReviewSourceComponent = ComponentType<ReviewSourceProps>;

export const literalSourceStyles = stylex.create({
  wrapped: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

function PlainCodeSource({ source }: CodeSourceProps) {
  return (
    <pre>
      <code>{source}</code>
    </pre>
  );
}

function PlainDiffSource({ patch, label, wrapped }: DiffSourceProps) {
  return (
    <ScrollRegion label={label}>
      <pre {...stylex.props(wrapped && literalSourceStyles.wrapped)}>
        <code>{patch}</code>
      </pre>
    </ScrollRegion>
  );
}

function PlainReviewSource({
  ref,
  label,
  files,
  wrapped,
  renderHeader,
  renderNote,
}: ReviewSourceProps) {
  const region = useRef<HTMLDivElement>(null);
  const reveal = (path: string) => {
    const index = files.findIndex((file) => file.path === path);
    region.current?.children[index]?.scrollIntoView({ block: "start" });
  };
  useImperativeHandle(ref, () => ({
    reveal,
    showStart: reveal,
    focus: () => region.current?.focus({ preventScroll: true }),
    position: () => undefined,
  }));
  return (
    <ScrollRegion ref={region} label={label}>
      {files.map(({ path, patch, collapsed, notes }) => (
        <section key={path}>
          {renderHeader(path)}
          {!collapsed && (
            <>
              {notes?.map(({ id }) => (
                <Fragment key={id}>{renderNote?.(id)}</Fragment>
              ))}
              {patch !== undefined && (
                <pre {...stylex.props(wrapped && literalSourceStyles.wrapped)}>
                  <code>{patch}</code>
                </pre>
              )}
            </>
          )}
        </section>
      ))}
    </ScrollRegion>
  );
}

interface Renderers {
  code: CodeSourceComponent;
  diff: DiffSourceComponent;
  review: ReviewSourceComponent;
}

// The host owns syntax highlighting, its themes and its worker pool. Packages
// present source through these slots instead of bundling a second highlighter.
const SourceRenderers = createContext<Renderers>({
  code: PlainCodeSource,
  diff: PlainDiffSource,
  review: PlainReviewSource,
});

export function CodeHighlightProvider({
  code,
  diff,
  review,
  children,
}: Renderers & { children: ReactNode }) {
  const renderers = useMemo(
    () => ({ code, diff, review }),
    [code, diff, review],
  );
  return <SourceRenderers value={renderers}>{children}</SourceRenderers>;
}

export function useCodeSource(): CodeSourceComponent {
  return use(SourceRenderers).code;
}

export function useDiffSource(): DiffSourceComponent {
  return use(SourceRenderers).diff;
}

export function useReviewSource(): ReviewSourceComponent {
  return use(SourceRenderers).review;
}
