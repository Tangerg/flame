import * as stylex from "@stylexjs/stylex";
import {
  Children,
  createContext,
  createElement,
  isValidElement,
  memo,
  use,
  useId,
  useMemo,
  type ComponentProps,
  type MouseEvent,
  type ReactElement,
} from "react";
import { ChevronDown } from "@flame/icons/react";
import ReactMarkdown, {
  type Components,
  type ExtraProps,
  type Options,
} from "react-markdown";
import rehypeRaw from "rehype-raw";
import rehypeSanitize, { defaultSchema } from "rehype-sanitize";
import remarkBreaks from "remark-breaks";
import remarkCjkFriendly from "remark-cjk-friendly";
import remarkGfm from "remark-gfm";
import { Callout } from "../basic/callout";
import { CodeBlock } from "./code-block";
import { Icon } from "../basic/font-scale";
import { ImageNotice } from "../basic/image-notice";
import { Kbd } from "../basic/kbd";
import { useMarkdownLabels } from "../markdown-labels";
import { isMarkdownFragment, rehypePlaces } from "./markdown-references";
import {
  CALLOUT_KINDS,
  fenceCaption,
  remarkCallouts,
  remarkFenceNotes,
  remarkLiteralHtml,
  remarkOneLine,
  taskListContent,
  visibleText,
  type CalloutKind,
} from "../markdown-syntax";
import { markQuoteLine, quoteLineRangeProps } from "./quote-source";
import { ScrollRegion } from "../basic/scroll-region";
import { TaskListItem } from "../basic/task-list-item";
import { InlineCode, ProseHeading, type ProseLevel } from "../basic/prose";
import { ProseCell, ProseHeaderCell, ProseTable } from "../basic/prose-table";
import { color, fontSize } from "../tokens.stylex";
import { rehypeTypesetting } from "./typesetting";

const WEB = /^https?:/i;
const ELSEWHERE = { target: "_blank", rel: "noopener noreferrer" };

const styles = stylex.create({
  // The row fills extend by one cell inset on both sides of the text column.
  tableRegion: { maxWidth: "none" },
  destination: { color: color.muted, fontSize: fontSize.uiSm },
});

/** What is inside a link opens nothing of its own. */
const Linked = createContext(false);

const linesOf = (node: ExtraProps["node"]) =>
  node?.position &&
  quoteLineRangeProps(node.position.start.line, node.position.end.line);

/** Each block starts on the side its own text starts on. */
function block(tag: "p" | "ul" | "ol" | "li") {
  return ({ node, ...props }: ComponentProps<typeof tag> & ExtraProps) =>
    createElement(tag, { dir: "auto", ...props, ...linesOf(node) });
}

const Item = block("li");

function heading(level: ProseLevel) {
  return function Heading({
    node,
    ...props
  }: ComponentProps<"h1"> & ExtraProps) {
    return <ProseHeading {...props} {...linesOf(node)} level={level} />;
  };
}

function goToPlace(event: MouseEvent<HTMLAnchorElement>) {
  const link = event.currentTarget;
  const id = link.getAttribute("href")!.slice(1);
  // The address belongs to the application, so the text is moved without it.
  event.preventDefault();
  const place = (link.getRootNode() as Document | ShadowRoot).getElementById(
    id,
  );
  if (!place) return;
  if (place.tabIndex < 0) place.tabIndex = -1;
  place.scrollIntoView({ block: "start" });
  place.focus({ preventScroll: true });
}

function MarkdownLink({
  node: _node,
  href = "",
  title,
  children,
  ...props
}: ComponentProps<"a"> & ExtraProps) {
  const label = <Linked value>{children}</Linked>;
  const words = visibleText(children);
  const isShown = [words, `mailto:${words}`, `http://${words}`].includes(href);
  if (isMarkdownFragment(href))
    return (
      <a {...props} href={href} title={title} onClick={goToPlace}>
        {label}
      </a>
    );
  if (WEB.test(href) || /^mailto:/i.test(href))
    return (
      <a
        {...props}
        {...(WEB.test(href) && ELSEWHERE)}
        href={href}
        title={title ?? (isShown ? undefined : href)}
      >
        {label}
      </a>
    );
  return (
    <span id={props.id} title={title}>
      {children}
      {href && !isShown && (
        <small {...stylex.props(styles.destination)}> ({href})</small>
      )}
    </span>
  );
}

function MarkdownImage({ src, alt, title }: ComponentProps<"img">) {
  const { image } = useMarkdownLabels();
  const linked = use(Linked);
  const address = typeof src === "string" ? src : "";
  if (WEB.test(address))
    return (
      <ImageNotice
        label={alt || title || address}
        title={title}
        href={linked ? undefined : address}
      />
    );
  return (
    <ImageNotice
      label={alt || undefined}
      detail={!address || /^data:/i.test(address) ? image : address}
      title={title}
    />
  );
}

type FencedCode = ReactElement<{ className?: string; "data-note"?: string }>;

function MarkdownCode({ node, children }: ComponentProps<"pre"> & ExtraProps) {
  const labels = useMarkdownLabels();
  const child = Children.toArray(children)[0];
  const fenced = isValidElement(child)
    ? (child as FencedCode).props
    : undefined;
  const language = fenced?.className?.match(/language-(\S+)/)?.[1];
  const lines = node?.position;
  return (
    <CodeBlock
      label={labels.codeBlock}
      language={language}
      caption={fenceCaption(language, fenced?.["data-note"]) || undefined}
      labels={labels.code}
      sourceBodyRef={(body) => {
        if (body && lines)
          markQuoteLine(body, lines.start.line, lines.end.line);
      }}
    >
      {visibleText(children).replace(/\n$/, "")}
    </CodeBlock>
  );
}

function MarkdownTable({
  node,
  ...props
}: ComponentProps<"table"> & ExtraProps) {
  const { table } = useMarkdownLabels();
  return (
    <ScrollRegion
      label={table}
      focusMode="overflow"
      data-focus-inset=""
      styles={styles.tableRegion}
    >
      <ProseTable {...props} {...linesOf(node)} />
    </ScrollRegion>
  );
}

// The parser makes elements of these, so each keeps its identity as the text changes.
const document: Components = {
  p: block("p"),
  ul: block("ul"),
  ol: block("ol"),
  td: ({ node, ...props }) => <ProseCell {...props} {...linesOf(node)} />,
  th: ({ node, ...props }) => <ProseHeaderCell {...props} {...linesOf(node)} />,
  h1: heading(1),
  h2: heading(2),
  h3: heading(3),
  h4: heading(4),
  h5: heading(5),
  h6: heading(6),
  a: MarkdownLink,
  img: MarkdownImage,
  pre: MarkdownCode,
  code: ({ node: _node, ...props }) => <InlineCode {...props} />,
  kbd: ({ children }) => <Kbd>{children}</Kbd>,
  li(props) {
    const task = props.className?.includes("task-list-item")
      ? taskListContent(props.children)
      : null;
    return task ? (
      <TaskListItem
        checked={task.checked}
        label={task.label}
        {...linesOf(props.node)}
      >
        {task.children}
      </TaskListItem>
    ) : (
      <Item {...props} />
    );
  },
  blockquote({ node, children }) {
    const kind = node?.properties.dataCallout as CalloutKind | undefined;
    return kind ? (
      <Callout kind={kind}>{children}</Callout>
    ) : (
      <blockquote dir="auto">{children}</blockquote>
    );
  },
  table: MarkdownTable,
  summary: ({ children }) => (
    <summary>
      {children}
      <Icon glyph={ChevronDown} size="xs" />
    </summary>
  ),
};

const { "*": _everywhere, ...attributes } = defaultSchema.attributes!;

/** What GitHub lets HTML do, without the frames and alignment of a web page. */
const LAYOUT_HTML: typeof defaultSchema = {
  ...defaultSchema,
  tagNames: defaultSchema.tagNames!.filter(
    (name) => !["div", "picture", "source", "span"].includes(name),
  ),
  attributes: {
    ...attributes,
    "*": ["alt", "checked", "dir", "id", "lang", "open", "title"],
    a: [...attributes.a!, "name"],
    blockquote: [["dataCallout", ...CALLOUT_KINDS]],
    code: [...attributes.code!, "dataNote"],
    li: [...attributes.li!, "value"],
    ol: [...attributes.ol!, "start"],
    td: ["align", "colSpan", "rowSpan"],
    th: ["align", "colSpan", "rowSpan", "scope"],
  },
  // `rehypePlaces` makes the names of every text its own.
  clobberPrefix: "",
};

const asLayout: NonNullable<Options["rehypePlugins"]> = [
  rehypeRaw,
  [rehypeSanitize, LAYOUT_HTML],
];

const asWritten = (address: string) => address;

export interface DocumentOptions {
  /** The text as its author wrote it. */
  children: string;
  /** Lines end where they were ended, as in a message. */
  breaks?: boolean;
  /** HTML is layout, as far as GitHub allows it. Otherwise it is part of the text. */
  html?: boolean;
}

export const MarkdownDocument = memo(function MarkdownDocument({
  breaks = false,
  html = false,
  children,
}: DocumentOptions) {
  const labels = useMarkdownLabels();
  const prefix = `${useId()}-`;
  const options = useMemo(
    (): Options => ({
      remarkPlugins: [
        remarkGfm,
        remarkCjkFriendly,
        remarkCallouts,
        remarkFenceNotes,
        ...(breaks ? [remarkBreaks] : []),
        ...(html ? [] : [remarkLiteralHtml]),
      ],
      remarkRehypeOptions: {
        clobberPrefix: "",
        footnoteLabel: labels.footnotes,
        footnoteBackLabel: (index, reuse) =>
          labels.backReference(`${index + 1}${reuse > 1 ? `-${reuse}` : ""}`),
      },
      rehypePlugins: [
        ...(html ? asLayout : []),
        [rehypePlaces, prefix],
        rehypeTypesetting,
      ],
    }),
    [labels, prefix, breaks, html],
  );
  return (
    <ReactMarkdown {...options} components={document} urlTransform={asWritten}>
      {children}
    </ReactMarkdown>
  );
});

const line: Components = {
  p: ({ children }) => <>{children}</>,
};

export const MarkdownLine = memo(function MarkdownLine({
  children,
}: {
  children: string;
}) {
  return (
    <ReactMarkdown
      remarkPlugins={[remarkOneLine, remarkCjkFriendly]}
      allowedElements={["p", "strong", "em", "code", "br"]}
      unwrapDisallowed
      components={line}
    >
      {children}
    </ReactMarkdown>
  );
});
