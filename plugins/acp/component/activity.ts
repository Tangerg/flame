import type { Translate } from "@flame/component-sdk";
import {
  ArrowRight,
  Brain,
  FileEdit,
  FileText,
  Globe,
  Search,
  SlidersHorizontal,
  Terminal,
  Trash,
  Wrench,
} from "@flame/icons/react";
import type { ActivityValue, IconGlyph } from "@flame/ui";
import { pathWithin } from "./sessions";
import type { ToolCall } from "./useTalk";

type Kind = NonNullable<ToolCall["kind"]>;

const ICONS: Record<Kind, IconGlyph> = {
  read: FileText,
  edit: FileEdit,
  delete: Trash,
  move: ArrowRight,
  search: Search,
  execute: Terminal,
  think: Brain,
  fetch: Globe,
  switch_mode: SlidersHorizontal,
  other: Wrench,
};

const ON_FILES = new Set<Kind>(["read", "edit", "delete", "move"]);

export const toolIcon = ({ kind = "other" }: ToolCall) => ICONS[kind];

export const isSettled = ({ status }: ToolCall) =>
  status === "completed" || status === "failed";

/** The files a call is about: the one, or the first and how many more. */
function filesOf(
  { path, others }: ToolCall,
  cwd: string,
  t: Translate,
): ActivityValue | undefined {
  if (!path) return;
  const file = pathWithin(cwd, path);
  if (others === 0) return { kind: "path", value: file };
  const name = file.slice(file.lastIndexOf("/") + 1);
  return {
    kind: "prose",
    value: t("tool.files", { file: name, count: others }),
  };
}

/** The same in words. */
export function filesNamed(tool: ToolCall, cwd: string, t: Translate) {
  return filesOf(tool, cwd, t)?.value;
}

/** The agent's own words for a call. Some agents only repeat its kind. */
export function ownTitle({ title, kind }: ToolCall) {
  const words = title?.trim();
  return words && words.toLowerCase() !== kind ? words : undefined;
}

/**
 * One line for a call: what is done, by its kind, and to what. A call of no known
 * kind goes by the agent's words.
 */
export function toolLine(
  tool: ToolCall,
  {
    cwd,
    isWaiting,
    isOver,
    t,
  }: { cwd: string; isWaiting: boolean; isOver: boolean; t: Translate },
) {
  const { kind = "other", status, answer } = tool;
  const isDone = isSettled(tool);
  const title = ownTitle(tool);
  const files = filesOf(tool, cwd, t);
  const verb = t(isDone || isOver ? `tool.did.${kind}` : `tool.does.${kind}`);
  const titled: ActivityValue | undefined = title
    ? { kind: kind === "execute" ? "machine" : "prose", value: title }
    : undefined;
  const subject = files && ON_FILES.has(kind) ? files : (titled ?? files);
  // The verb of a call that waits to be allowed would say that it is under way.
  const isTitled = !!titled && (isWaiting || kind === "other");
  return {
    label: isTitled ? titled : verb,
    detail: !isTitled ? subject : isWaiting ? undefined : files,
    ...(answer?.startsWith("reject")
      ? { status: t("tool.rejected") }
      : status === "failed"
        ? { status: t("tool.failed"), tone: "danger" as const }
        : isOver && !isDone
          ? { status: t("tool.unfinished") }
          : isWaiting
            ? { status: t("state.waiting"), tone: "warning" as const }
            : {}),
  };
}
