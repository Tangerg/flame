import { useId } from "react";
import type { ProseProps } from "@flame/ui";
import /* @flame-lazy:math-styles */ "katex/dist/katex.min.css";
import { useT } from "@/lib/i18n/index";
import type { RevealedText } from "@/ui/atoms/stream-reveal";
import { useVisibleTextMaterial } from "../messageVisibleMaterial";
import { ReplyWait } from "../ReplyWait";
import { MarkdownProse } from "./MarkdownProse";
import { useMarkdown } from "./readMarkdown";

export function MarkdownRenderer({
  view,
  scale,
  pending,
  isAnswer,
}: {
  view: RevealedText;
  scale: ProseProps["scale"];
  /** More of the text is to come. */
  pending: boolean;
  /** Written by the model, not by a person. */
  isAnswer: boolean;
}) {
  const t = useT();
  const prefix = `user-content-${useId()}-`;
  const blocks = useMarkdown({ view, pending, prefix, dataTables: isAnswer, t });
  useVisibleTextMaterial(!pending && view.arrivals.length === 0);
  // A table header or a fence may arrive well before anything we can draw.
  if (pending && isAnswer && view.text && blocks.length === 0) return <ReplyWait waiting />;
  return (
    <MarkdownProse text={view.text} scale={scale} pending={pending}>
      {blocks}
    </MarkdownProse>
  );
}
