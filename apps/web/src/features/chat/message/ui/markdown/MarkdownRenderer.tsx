import { memo, useId, useMemo } from "react";
import ReactMarkdown, { defaultUrlTransform } from "react-markdown";
import rehypeKatex from "rehype-katex";
import /* @flame-lazy:math-styles */ "katex/dist/katex.min.css";
import { remarkSyntax } from "./remarkSyntax";
import { remarkTableColumns } from "./remarkTableColumns";
import { remarkDataTables } from "./remarkDataTables";
import { MarkdownStream, markdownComponents, type AssistantMarkdown } from "./markdownComponents";
import { rehypeAssistantFences, rehypeStreamText, streamingMarkdown } from "./streamMarkdown";
import type { RevealedText } from "@/ui/atoms/stream-reveal";
import type { PluggableList } from "unified";
import { MARKDOWN_COPY_ROOT } from "./markdownSelectionCopy";
import { rehypeFileRefs } from "./rehypeFileRefs";
import { isInlineImage } from "@/lib/inlineImage";
import {
  isHanText,
  isMarkdownFragment,
  rehypeFootnoteLabels,
  rehypeTypesetting,
  remarkCallouts,
} from "@flame/ui";
import { useVisibleTextMaterial } from "../messageVisibleMaterial";
import { useT } from "@/lib/i18n/index";

const markdownUrlTransform: NonNullable<
  React.ComponentProps<typeof ReactMarkdown>["urlTransform"]
> = (value, _key, node) =>
  (node.tagName === "img" && isInlineImage(value)) ||
  (node.tagName === "a" && isMarkdownFragment(value))
    ? value
    : defaultUrlTransform(value);

export const MarkdownRenderer = memo(function MarkdownRenderer({
  text,
  arrivals = [],
  pending = false,
  render,
}: {
  text: string;
  arrivals?: RevealedText["arrivals"];
  pending?: boolean;
  render?: AssistantMarkdown;
}) {
  const t = useT();
  const footnotePrefix = `user-content-${useId()}-`;
  const first = arrivals[0]?.start;
  const { markdown, codeStart } = pending ? streamingMarkdown(text) : { markdown: text };
  useVisibleTextMaterial(!pending && first === undefined);
  const hasFences = !!render?.blocks.size;
  const rehypePlugins = useMemo<PluggableList>(() => {
    const labels: [typeof rehypeFootnoteLabels, string] = [rehypeFootnoteLabels, footnotePrefix];
    const plugins: PluggableList = [labels, rehypeFileRefs, rehypeTypesetting, rehypeKatex];
    if (hasFences) plugins.push(rehypeAssistantFences);
    if (first !== undefined) plugins.push([rehypeStreamText, first, text]);
    return plugins;
  }, [footnotePrefix, first, text, hasFences]);

  return (
    <div
      {...MARKDOWN_COPY_ROOT}
      className="md"
      data-prose=""
      data-han={isHanText(text) ? "" : undefined}
      dir="auto"
      aria-busy={pending || undefined}
    >
      <MarkdownStream value={{ view: { text, arrivals }, codeStart, render }}>
        <ReactMarkdown
          remarkPlugins={[
            [remarkTableColumns, { pending }],
            ...remarkSyntax,
            [remarkDataTables, render ? { pending } : false],
            remarkCallouts,
          ]}
          remarkRehypeOptions={{
            clobberPrefix: footnotePrefix,
            footnoteLabel: t("message.markdown.footnotes"),
            footnoteBackLabel: (index, reuse) =>
              t("message.markdown.backReference", {
                reference: `${index + 1}${reuse > 1 ? `-${reuse}` : ""}`,
              }),
          }}
          rehypePlugins={rehypePlugins}
          components={markdownComponents}
          urlTransform={markdownUrlTransform}
        >
          {markdown}
        </ReactMarkdown>
      </MarkdownStream>
    </div>
  );
});
