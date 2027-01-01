import { useExtensionPoint } from "@/extensions/selectors/extensions";
import {
  ASSISTANT_BLOCK_RENDERER,
  type AssistantBlockProps,
} from "@/features/chat/public/assistantBlocks";
import { RendererFallback, useRendererChoice } from "@/features/plugins/public/renderers";
import type { BlockStatus, AssistantTextSource } from "@/features/agent/public/contentBlock";
import { FORMULA_CLASS } from "./remarkFormulas";
import type { RenderFences } from "./streamMarkdown";
import type { Element, RootContent } from "hast";
import type { Components, ExtraProps } from "react-markdown";
import * as stylex from "@stylexjs/stylex";
import {
  Callout,
  InlineCode,
  ProseCell,
  ProseHeaderCell,
  ProseHeading,
  TableReader,
  TaskListItem,
  taskListContent,
  visibleText,
  type CalloutKind,
  type ProseLevel,
  type TableReaderPreviewProps,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import {
  Children,
  cloneElement,
  createContext,
  isValidElement,
  use,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react";
import { CodeArtifact } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { copyRichText } from "@/lib/clipboard";
import {
  FileRefLink,
  FileReferencePresentationContext,
} from "@/features/workspace/public/FileRefLink";
import { parseWorkspaceFileHref } from "@/features/agent/public/fileRefs";
import { MarkdownImage } from "@/features/chat/message/ui/markdown/MarkdownImage";
import { BlockFormula, InlineFormula } from "@/features/chat/message/ui/markdown/MarkdownMath";
import { MermaidBlock } from "@/features/chat/message/ui/markdown/MermaidBlock";
import { SvgArtifact } from "@/features/chat/message/ui/markdown/SvgArtifact";
import { artifactMargin } from "@/ui/atoms/artifact-frame";
import { notCopied } from "@/ui/atoms/excerpt";
import { bornAt, StreamText } from "@/ui/atoms/stream-text";
import type { RevealedText } from "@/ui/atoms/stream-reveal";

const styles = stylex.create({
  media: { maxWidth: "none", textAlign: "left" },
  gallery: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    gap: space.s3,
  },
  picture: { width: "100%" },
});

const WHITESPACE_ONLY = /^\s*$/;
const FENCE_LANGUAGE = /language-([\w+-]+)/;
const SVG_SOURCE = /^\s*(?:<\?xml[^>]*>\s*)?<svg[\s>]/i;
const MARKUP = new Set(["xml", "html", "htm"]);

type MarkdownImageElementProps = ComponentProps<typeof MarkdownImage> & {
  node?: { tagName?: string };
};

function imageOnlyParagraph(children: ReactNode): ReactElement<MarkdownImageElementProps>[] | null {
  const material = Children.toArray(children).filter(
    (child) =>
      !(typeof child === "string" && WHITESPACE_ONLY.test(child)) &&
      !(isValidElement(child) && child.type === "br"),
  );
  if (
    material.length === 0 ||
    !material.every(
      (child): child is ReactElement<MarkdownImageElementProps> =>
        isValidElement<MarkdownImageElementProps>(child) && child.props.node?.tagName === "img",
    )
  ) {
    return null;
  }
  return material;
}

function imagesDeferToTheLink(children: ReactNode): ReactNode {
  return Children.map(children, (child) => {
    if (!isValidElement<MarkdownImageElementProps & { children?: ReactNode }>(child)) return child;
    if (child.props.node?.tagName === "img") return cloneElement(child, { linked: true });
    const inner = child.props.children;
    return inner === undefined
      ? child
      : cloneElement(child, { children: imagesDeferToTheLink(inner) });
  });
}

/** The fences of an answer that plugins draw, by their places in it. */
export const AssistantFences = createContext<
  { source: AssistantTextSource; status: BlockStatus; blocks: RenderFences } | undefined
>(undefined);

function AssistantFence(props: AssistantBlockProps) {
  const renderers = useExtensionPoint(ASSISTANT_BLOCK_RENDERER);
  const { language } = props.input;
  const candidates = renderers.filter((item) => item.language === language);
  const { renderer, control } = useRendererChoice("assistantBlock", language, candidates);
  if (!renderer) {
    return (
      <RendererFallback>
        {control}
        {props.fallback}
      </RendererFallback>
    );
  }
  const Block = renderer.component;
  return (
    <div {...stylex.props(artifactMargin)}>
      {control}
      <Block key={renderer.id} {...props} />
    </div>
  );
}

/** What is coming in a block of the text. There is nothing of it in one that is complete. */
export interface BlockStream {
  arrivals: RevealedText["arrivals"];
  /** Where the code begins that is being written, and all of it that the text has just as it is. */
  codeStart?: number;
  code?: string;
  /** The words of a cell come together. */
  inTable?: boolean;
}

/**
 * For what stands deep in a block. React looks for its readers in all of the block at each change,
 * so a fence, which can be long, is handed its stream.
 */
export const MarkdownStream = createContext<BlockStream | undefined>(undefined);

function TablePreview({ children, navigation }: TableReaderPreviewProps) {
  return (
    <FileReferencePresentationContext value={navigation}>
      {children}
    </FileReferencePresentationContext>
  );
}

function MarkdownTable({ children, node }: ComponentProps<"table"> & ExtraProps) {
  const t = useT();
  const stream = use(MarkdownStream);
  return (
    <TableReader
      labels={{
        content: t("message.table.content"),
        expand: t("message.table.expand"),
        viewFull: t("message.table.viewFull"),
        rows: (count) => t("message.table.rows", { count }),
        preview: t("message.table.preview"),
        close: t("message.table.closePreview"),
      }}
      copy={{
        label: t("message.table.copy"),
        copiedLabel: t("common.copied"),
        material: () => node?.data?.source ?? "",
        write: copyRichText,
      }}
      Preview={TablePreview}
    >
      <MarkdownStream value={stream && { ...stream, inTable: true }}>{children}</MarkdownStream>
    </TableReader>
  );
}

// A reply has no title of its own, so its first two levels stand side by side in the outline.
function heading(level: ProseLevel) {
  return function MarkdownHeading({ node: _node, ...props }: ComponentProps<"h2"> & ExtraProps) {
    return <ProseHeading {...props} level={level} rank={Math.max(level, 2)} />;
  };
}

function ArrivingText({ text, offset }: { text: string; offset: number }) {
  const stream = use(MarkdownStream);
  if (!stream) return text;
  const { arrivals, inTable } = stream;
  return <StreamText text={text} offset={offset} arrivals={arrivals} together={inTable} />;
}

function MarkdownSpan({ node, ...props }: ComponentProps<"span"> & ExtraProps) {
  const offset = node?.properties.dataStreamOffset;
  if (typeof offset === "number" && typeof props.children === "string") {
    return <ArrivingText text={props.children} offset={offset} />;
  }
  return <span {...props} />;
}

function MarkdownParagraph({ children, className }: ComponentProps<"p">) {
  const images = imageOnlyParagraph(children);
  if (images && images.length > 1) {
    const galleryImages = images.map((image, index) =>
      cloneElement(image, { key: `${image.props.src ?? index}-${index}`, layout: "paragraph" }),
    );
    return <p {...stylex.props(styles.media, styles.gallery)}>{galleryImages}</p>;
  }
  if (images?.length === 1) {
    const image = images[0]!;
    const paragraphImage = cloneElement(image, {
      key: image.props.src ?? 0,
      layout: "paragraph",
    });
    return <p {...stylex.props(styles.media, styles.picture)}>{paragraphImage}</p>;
  }
  return (
    <p className={className} dir="auto">
      {children}
    </p>
  );
}

function MarkdownList({ children, className }: ComponentProps<"ul">) {
  return (
    <ul className={className} dir="auto">
      {children}
    </ul>
  );
}

function MarkdownOrderedList({ children, className, start }: ComponentProps<"ol">) {
  return (
    <ol className={className} dir="auto" start={start}>
      {children}
    </ol>
  );
}

function MarkdownItem({
  children,
  className,
  node: _node,
  ...props
}: ComponentProps<"li"> & ExtraProps) {
  const task = className?.includes("task-list-item") ? taskListContent(children) : null;
  if (task) {
    return (
      <TaskListItem {...props} checked={task.checked} label={task.label}>
        {task.children}
      </TaskListItem>
    );
  }
  return (
    <li className={className} {...props}>
      {children}
    </li>
  );
}

function MarkdownQuote({
  children,
  "data-callout": kind,
}: ComponentProps<"blockquote"> & { "data-callout"?: CalloutKind }) {
  if (kind) return <Callout kind={kind}>{children}</Callout>;
  return <blockquote dir="auto">{children}</blockquote>;
}

interface FenceProps {
  language: string;
  code: string;
  stream?: ComponentProps<typeof CodeArtifact>["stream"];
  /** When it came, if it came as a whole and is still coming in. */
  born?: number;
}

function CodeFence({ language, code, stream, born }: FenceProps) {
  if (language === "mermaid") return <MermaidBlock code={code} isWriting={!!stream} />;
  if (stream) return <CodeArtifact lang={language} code={code} stream={stream} />;
  if (language === "math") return <BlockFormula source={code} born={born} />;
  if (language === "svg" || (MARKUP.has(language) && SVG_SOURCE.test(code))) {
    return <SvgArtifact code={code} lang={language} />;
  }
  return <CodeArtifact lang={language} code={code} />;
}

function PluginFence({ start, ...props }: FenceProps & { start: number }) {
  const fences = use(AssistantFences);
  const fence = fences?.blocks.get(start);
  if (!fences || fence?.language !== props.language) return <CodeFence {...props} />;
  const { source, status } = fences;
  const id = `${source.block}:${start}`;
  return (
    <AssistantFence
      key={id}
      source={source}
      input={Object.freeze({ id, status, ...fence })}
      fallback={<CodeArtifact lang="text" code={props.code} stream={props.stream} />}
    />
  );
}

/** The code in a fence. */
export function fenceCode(block: RootContent | undefined): Element | undefined {
  if (block?.type !== "element" || block.tagName !== "pre") return;
  const [code] = block.children;
  return code?.type === "element" ? code : undefined;
}

/** What is written in a fence. */
export function fenceText({ children: [text] }: Element): string {
  return text?.type === "text" ? text.value.replace(/\n$/, "") : "";
}

/** A fence, and the stream that it comes with while it is written. */
export function MarkdownFence({
  node,
  stream,
  start,
}: {
  node: Element;
  stream?: BlockStream;
  /** Where a fence begins that a plugin may draw. */
  start?: number;
}) {
  const code = fenceCode(node)!;
  const place = node.position!;
  const language = FENCE_LANGUAGE.exec(String(code.properties.className))?.[1]?.toLowerCase();
  // A list can hold fences that are complete before the one that is written.
  const isWritten = stream?.codeStart !== undefined && place.end.offset! >= stream.codeStart;
  const written = isWritten ? stream : undefined;
  const fence = {
    code: written?.code ?? fenceText(code),
    stream: written && { arrivals: written.arrivals, offset: written.codeStart! },
    born: stream && bornAt(stream.arrivals, place.start.offset!),
  };
  if (!language) return <CodeArtifact lang="text" code={fence.code} stream={fence.stream} />;
  return start === undefined ? (
    <CodeFence language={language} {...fence} />
  ) : (
    <PluginFence start={start} language={language} {...fence} />
  );
}

function MarkdownPre({ children, node }: ComponentProps<"pre"> & ExtraProps) {
  const stream = use(MarkdownStream);
  return node && fenceCode(node) ? <MarkdownFence node={node} stream={stream} /> : <>{children}</>;
}

function ArrivingFormula({ source, offset }: { source: string; offset: number }) {
  const stream = use(MarkdownStream);
  return <InlineFormula source={source} born={stream && bornAt(stream.arrivals, offset)} />;
}

function MarkdownCode({ node, ...props }: ComponentProps<"code"> & ExtraProps) {
  if (props.className?.includes(FORMULA_CLASS)) {
    return (
      <ArrivingFormula source={String(props.children)} offset={node!.position!.start.offset!} />
    );
  }
  return <InlineCode {...props} />;
}

function MarkdownCell({ node: _node, ...props }: ComponentProps<"td"> & ExtraProps) {
  return <ProseCell {...props} />;
}

function MarkdownHeaderCell({ node: _node, ...props }: ComponentProps<"th"> & ExtraProps) {
  return <ProseHeaderCell {...props} />;
}

function MarkdownPicture({
  src,
  alt,
  title,
  layout,
  linked,
}: ComponentProps<"img"> & Pick<MarkdownImageElementProps, "layout" | "linked">) {
  return <MarkdownImage src={src} alt={alt} title={title} layout={layout} linked={linked} />;
}

function MarkdownLink({
  href,
  title,
  children,
  node: _node,
  "data-file-ref": path,
  "data-file-line": line,
  ...props
}: ComponentProps<"a"> & ExtraProps & { "data-file-ref"?: string; "data-file-line"?: string }) {
  if (path) {
    return <FileRefLink path={path} line={Number(line) || 0} label={visibleText(children)} />;
  }
  const ref = href && parseWorkspaceFileHref(href);
  const label = imagesDeferToTheLink(children);
  if (ref) {
    return (
      <FileRefLink path={ref.path} line={ref.line} title={title}>
        {label}
      </FileRefLink>
    );
  }
  const leaves = href && !href.startsWith("#");
  return (
    <a
      {...props}
      href={href || undefined}
      target={leaves ? "_blank" : undefined}
      rel={leaves ? "noopener noreferrer" : undefined}
      title={title}
      {...(Object.hasOwn(props, "data-footnote-backref") && notCopied)}
    >
      {label}
    </a>
  );
}

// ReactMarkdown uses tag renderers as component types; source changes must keep their identity.
export const markdownComponents: Components = {
  h1: heading(1),
  h2: heading(2),
  h3: heading(3),
  h4: heading(4),
  h5: heading(5),
  h6: heading(6),
  p: MarkdownParagraph,
  span: MarkdownSpan,
  ul: MarkdownList,
  ol: MarkdownOrderedList,
  li: MarkdownItem,
  blockquote: MarkdownQuote,
  pre: MarkdownPre,
  code: MarkdownCode,
  table: MarkdownTable,
  td: MarkdownCell,
  th: MarkdownHeaderCell,
  img: MarkdownPicture,
  a: MarkdownLink,
};
