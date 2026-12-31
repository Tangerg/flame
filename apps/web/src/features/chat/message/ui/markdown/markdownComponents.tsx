import { useExtensionPoint } from "@/extensions/selectors/extensions";
import {
  ASSISTANT_BLOCK_RENDERER,
  type AssistantBlockProps,
} from "@/features/chat/public/assistantBlocks";
import { RendererFallback, useRendererChoice } from "@/features/plugins/public/renderers";
import type { BlockStatus, AssistantTextSource } from "@/features/agent/public/contentBlock";
import type { renderFences } from "./streamMarkdown";
import { type Components, type ExtraProps } from "react-markdown";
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
import { MarkdownMath } from "@/features/chat/message/ui/markdown/MarkdownMath";
import { MermaidBlock } from "@/features/chat/message/ui/markdown/MermaidBlock";
import { SvgArtifact } from "@/features/chat/message/ui/markdown/SvgArtifact";
import { StreamText } from "@/ui/atoms/stream-text";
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

export type AssistantMarkdown = ReturnType<typeof renderFences> & {
  source: AssistantTextSource;
  status: BlockStatus;
};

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
    <>
      {control}
      <Block key={renderer.id} {...props} />
    </>
  );
}

export const MarkdownStream = createContext<{
  view: RevealedText;
  codeStart?: number;
  render?: AssistantMarkdown;
  inTable?: boolean;
} | null>(null);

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
  if (!stream) throw new Error("markdown: table source requires its reading owner");
  const markdownSource = stream.view.text;
  const start = node?.position?.start.offset;
  const end = node?.position?.end.offset;
  const tableSource =
    typeof start === "number" && typeof end === "number"
      ? markdownSource.slice(start, end)
      : markdownSource;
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
        material: tableSource,
        write: copyRichText,
      }}
      Preview={TablePreview}
    >
      <MarkdownStream value={{ ...stream, inTable: true }}>{children}</MarkdownStream>
    </TableReader>
  );
}

// A reply has no title of its own, so its first two levels stand side by side in the outline.
function heading(level: ProseLevel) {
  return function MarkdownHeading({ node: _node, ...props }: ComponentProps<"h2"> & ExtraProps) {
    return <ProseHeading {...props} level={level} rank={Math.max(level, 2)} />;
  };
}

function MarkdownSpan({ className, node, ...props }: ComponentProps<"span"> & ExtraProps) {
  const stream = use(MarkdownStream);
  const offset = node?.properties.dataStreamOffset;
  if (stream && typeof offset === "number" && typeof props.children === "string") {
    return (
      <StreamText
        text={props.children}
        offset={offset}
        view={stream.view}
        together={stream.inTable}
      />
    );
  }
  return className?.split(/\s+/).includes("katex-display") ? (
    <MarkdownMath className={className} {...props} />
  ) : (
    <span className={className} {...props} />
  );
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

function MarkdownPre({ children, node }: ComponentProps<"pre"> & ExtraProps) {
  const stream = use(MarkdownStream);
  const child = Children.toArray(children)[0];
  if (
    Children.count(children) === 1 &&
    isValidElement<{
      children?: ReactNode;
      className?: string;
      node?: { tagName?: string };
    }>(child) &&
    child.props.node?.tagName === "code" &&
    !child.props.className
  ) {
    const code = String(child.props.children ?? "").replace(/\n$/, "");
    return <CodeArtifact lang="text" code={code} stream={codeStream(stream, node)} />;
  }
  return <>{children}</>;
}

function MarkdownCode({ className, children, node }: ComponentProps<"code"> & ExtraProps) {
  const stream = use(MarkdownStream);
  const language = FENCE_LANGUAGE.exec(className ?? "")?.[1]?.toLowerCase();
  if (!language) return <InlineCode>{children}</InlineCode>;
  const code = String(children ?? "").replace(/\n$/, "");
  const live = codeStream(stream, node);
  const start = node?.properties.dataFenceStart;
  const render = stream?.render;
  const fence = typeof start === "number" ? render?.blocks.get(start) : undefined;
  if (fence && render && fence.language === language) {
    const { source, status } = render;
    const id = `${source.block}:${start}`;
    return (
      <AssistantFence
        key={id}
        source={source}
        input={Object.freeze({ id, status, ...fence })}
        fallback={<CodeArtifact lang="text" code={code} stream={live} />}
      />
    );
  }
  if (language === "mermaid") return <MermaidBlock code={code} isWriting={!!live} />;
  if (live) return <CodeArtifact lang={language} code={code} stream={live} />;
  if (language === "svg" || (MARKUP.has(language) && SVG_SOURCE.test(code))) {
    return <SvgArtifact code={code} lang={language} />;
  }
  return <CodeArtifact lang={language} code={code} />;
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
  if (path)
    return <FileRefLink path={path} line={Number(line) || 0} label={visibleText(children)} />;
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
      data-markdown-copy={Object.hasOwn(props, "data-footnote-backref") ? "exclude" : undefined}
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

function codeStream(
  stream: { view: RevealedText; codeStart?: number } | null,
  node: ExtraProps["node"],
) {
  if (stream?.codeStart === undefined || (node?.position?.end.offset ?? 0) < stream.codeStart) {
    return undefined;
  }
  return { view: stream.view, offset: stream.codeStart };
}
