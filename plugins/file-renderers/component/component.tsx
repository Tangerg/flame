import { Children, isValidElement, useMemo, type ReactNode } from "react";
import ReactMarkdown, {
  type Components,
  type ExtraProps,
} from "react-markdown";
import remarkCjkFriendly from "remark-cjk-friendly";
import remarkGfm from "remark-gfm";
import {
  codeLabels,
  type FileComponentProps,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import {
  Callout,
  CodeBlock,
  DocumentBody,
  ImageNotice,
  Panel,
  PanelHost,
  ScrollRegion,
  TaskListItem,
  isHanText,
  isMarkdownFragment,
  markQuoteLine,
  quoteLineRangeProps,
  rehypeTypesetting,
  remarkCallouts,
  taskListContent,
  visibleText,
  type CalloutKind,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

function blockChildren(children: ReactNode): ReactNode[] {
  return Children.toArray(children).filter(
    (child) => typeof child !== "string" || child.trim() !== "",
  );
}

const remarkPlugins = [remarkGfm, remarkCjkFriendly, remarkCallouts];
const rehypePlugins = [rehypeTypesetting];

function sourceRange(node: ExtraProps["node"]) {
  const position = node?.position;
  return (
    position && quoteLineRangeProps(position.start.line, position.end.line)
  );
}

// Destinations stay visible as text; no authored URL is assigned to a DOM attribute.
function markdownComponents(t: Translate): Components {
  return {
    a({ children, href, title }) {
      return (
        <span title={title}>
          {children}
          {href &&
            !isMarkdownFragment(href) &&
            visibleText(children) !== href && (
              <small data-slot="link-destination"> ({href})</small>
            )}
        </span>
      );
    },
    img({ src, alt, title }) {
      const source = typeof src === "string" ? src : "";
      return (
        <ImageNotice
          label={alt || undefined}
          title={title}
          detail={/^data:/i.test(source) ? t("image.embedded") : source}
        />
      );
    },
    pre({ children, node }) {
      const child = Children.toArray(children)[0];
      if (
        !isValidElement<{
          children?: ReactNode;
          className?: string;
          node?: { data?: { meta?: string } };
        }>(child)
      )
        return children;
      const language = child.props.className?.match(/language-([^\s]+)/)?.[1];
      const caption = [language, child.props.node?.data?.meta]
        .filter(Boolean)
        .join(" ");
      const position = node?.position;
      return (
        <CodeBlock
          label={t("code.block", { n: node?.position?.start.line ?? 1 })}
          language={language}
          caption={caption || undefined}
          sourceBodyRef={(body) => {
            if (body && position)
              markQuoteLine(body, position.start.line, position.end.line);
          }}
          labels={codeLabels(t)}
        >
          {String(child.props.children ?? "").replace(/\n$/, "")}
        </CodeBlock>
      );
    },
    code({ children }) {
      return <code dir="ltr">{children}</code>;
    },
    li({ children, className, node }) {
      const task = className?.includes("task-list-item")
        ? taskListContent(children)
        : null;
      return task ? (
        <TaskListItem
          checked={task.checked}
          label={task.label}
          {...sourceRange(node)}
        >
          {task.children}
        </TaskListItem>
      ) : (
        <li {...sourceRange(node)}>{children}</li>
      );
    },
    ol({ children, start, className }) {
      return (
        <ol dir="auto" start={start} className={className}>
          {blockChildren(children)}
        </ol>
      );
    },
    ul({ children, className }) {
      return (
        <ul dir="auto" className={className}>
          {blockChildren(children)}
        </ul>
      );
    },
    blockquote({ children, node }) {
      const kind = node?.properties.dataCallout as CalloutKind | undefined;
      return kind ? (
        <Callout kind={kind}>{blockChildren(children)}</Callout>
      ) : (
        <blockquote dir="auto">{children}</blockquote>
      );
    },
    table({ children, node }) {
      return (
        <ScrollRegion
          label={t("table.label", { n: node?.position?.start.line ?? 1 })}
        >
          <table dir="auto" {...sourceRange(node)}>
            {children}
          </table>
        </ScrollRegion>
      );
    },
    th({ children, style, node }) {
      return (
        <th dir="auto" style={style} {...sourceRange(node)}>
          {children}
        </th>
      );
    },
    td({ children, style, node }) {
      return (
        <td dir="auto" style={style} {...sourceRange(node)}>
          {children}
        </td>
      );
    },
    p({ children, node }) {
      return (
        <p dir="auto" {...sourceRange(node)}>
          {children}
        </p>
      );
    },
    h1({ children, node }) {
      return (
        <h1 dir="auto" {...sourceRange(node)}>
          {children}
        </h1>
      );
    },
    h2({ children, node }) {
      return (
        <h2 dir="auto" {...sourceRange(node)}>
          {children}
        </h2>
      );
    },
    h3({ children, node }) {
      return (
        <h3 dir="auto" {...sourceRange(node)}>
          {children}
        </h3>
      );
    },
    h4({ children, node }) {
      return (
        <h4 dir="auto" {...sourceRange(node)}>
          {children}
        </h4>
      );
    },
    h5({ children, node }) {
      return (
        <h5 dir="auto" {...sourceRange(node)}>
          {children}
        </h5>
      );
    },
    h6({ children, node }) {
      return (
        <h6 dir="auto" {...sourceRange(node)}>
          {children}
        </h6>
      );
    },
  };
}

export function Markdown({ context, locale }: FileComponentProps) {
  const file = context.file;
  if (!file) throw new Error("Markdown requires a captured file context");
  const t = useTranslator(CATALOGS, locale);
  const components = useMemo(() => markdownComponents(t), [t]);
  return (
    <PanelHost density="compact">
      <Panel label={t("panel.label")} style={{ marginInline: 0 }}>
        <DocumentBody han={isHanText(file.content)}>
          <ReactMarkdown
            remarkPlugins={remarkPlugins}
            rehypePlugins={rehypePlugins}
            components={components}
            urlTransform={(url) => url}
          >
            {file.content}
          </ReactMarkdown>
        </DocumentBody>
      </Panel>
    </PanelHost>
  );
}
