import type { Nodes } from "mdast";
import { fromMarkdown } from "mdast-util-from-markdown";
import type { Translate } from "@/lib/i18n/index";
import { subagentNote, subagentTask, type Subagent } from "./subagents";

// Far more than the two lines that show, whatever the width.
const PREVIEW_CHARS = 600;

// Only what ends a block tells it from the next one on the same line.
function runOn(blocks: string[]): string {
  return blocks.filter(Boolean).reduce((text, block) => {
    if (/[\u3000-\u303f\uff00-\uffef]$/u.test(text)) return text + block;
    return text ? `${text}${/[.,:;!?…]$/u.test(text) ? "" : " ·"} ${block}` : block;
  }, "");
}

function words(node: Nodes): string {
  if ("value" in node) return node.type === "html" ? "" : node.value;
  if (!("children" in node)) return node.type === "break" ? " " : "";
  const parts = node.children.map(words);
  return node.type === "root" || node.type === "list" || node.type === "listItem"
    ? runOn(parts)
    : parts.join("");
}

/** What tells a subagent from others in a list: how far it is, its answer, or else its task. */
export function subagentPreview(
  t: Translate,
  subagent: Subagent,
  workspacePath?: string,
): string | undefined {
  const { call } = subagent;
  const note = subagentNote(t, subagent, workspacePath);
  if (note) return note;
  const text =
    (call.status === "ok" && typeof call.result === "string" && call.result) || subagentTask(call);
  return text && words(fromMarkdown(text.slice(0, PREVIEW_CHARS)));
}
