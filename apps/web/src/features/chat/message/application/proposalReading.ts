import type { ApprovalPreview, MatchSubject, Proposal, Risk } from "@flame/runtime-client/wire";
import { isJSONObject, prettyJSON } from "@frame/sdk/json";
import {
  builtinToolName,
  recordedPath,
  requestedFileChanges,
  toolActionLabel,
  type FileChange,
} from "@/features/agent/public/messagePresentation";
import { readReplacement } from "@/features/chat/public/tools/rendering";
import { isMessageKey, type Translate } from "@/lib/i18n/index";

/** An approval taken apart: what it asks, and what has to be seen before answering. */
export interface ProposalReading {
  question: string;
  /** What it is for and how it runs, in words. */
  details: string[];
  command?: string;
  script?: string;
  /** The changes line by line. */
  files: readonly FileChange[];
  /** A patch that names no file. */
  patch?: string;
  /** Texts too far apart to compare by lines. */
  replaced?: { before: string; after: string };
  /** The arguments that nothing above shows. */
  others?: string;
}

const FILE_QUESTION = {
  added: "approval.ask.create",
  modified: "approval.ask.edit",
  moved: "approval.ask.edit",
  deleted: "approval.ask.delete",
} as const;

// A limit on the time changes nothing about what runs.
const SHELL_ARGUMENTS = [
  "command",
  "description",
  "run_in_background",
  "timeout_millis",
  "auto_background_after_seconds",
];
const SCRIPT_ARGUMENTS = ["script", "summary", "tools"];
const EDIT_ARGUMENTS = ["path", "patch", "old_string", "new_string", "replace_all"];

const text = (value: unknown) => (typeof value === "string" && value.trim() ? value : undefined);

export function readProposal(
  t: Translate,
  { tool: source, title, arguments: given }: Proposal,
  workspacePath?: string,
): ProposalReading {
  const tool = { name: source.name, title, source };
  const name = builtinToolName(tool);
  const args = isJSONObject(given) ? given : {};
  const files = requestedFileChanges(name, args);
  const [file] = files;
  const command = name === "shell" ? text(args.command) : undefined;
  const script = name === "run_script" ? text(args.script) : undefined;
  const path = name === "read" ? text(args.path) : undefined;
  const isCompared = files.every(({ patch }) => patch);
  const replacement = isCompared ? undefined : readReplacement(args);
  const patch = file || name !== "apply_patch" ? undefined : text(args.patch);
  const details: string[] = [];
  let question: string;
  let shown: readonly string[] = [];
  if (command) {
    question = t("approval.ask.command");
    shown = SHELL_ARGUMENTS;
    const purpose = text(args.description)?.trim();
    if (purpose && purpose !== command.trim()) details.push(purpose);
    if (args.run_in_background === true) details.push(t("approval.detail.background"));
  } else if (script) {
    question = t("approval.ask.script");
    shown = SCRIPT_ARGUMENTS;
    const summary = text(args.summary);
    if (summary) details.push(summary);
    if (Array.isArray(args.tools)) {
      details.push(t("approval.detail.scriptTools", { tools: args.tools.join(", ") }));
    }
  } else if (file) {
    question =
      files.length > 1
        ? t("approval.ask.editFiles", { count: files.length })
        : t(FILE_QUESTION[file.status], { file: recordedPath(file.path, workspacePath) });
    if (isCompared || replacement) shown = EDIT_ARGUMENTS;
    if (args.replace_all === true) details.push(t("approval.detail.everyMatch"));
  } else if (path) {
    question = t("approval.ask.read", { file: recordedPath(path, workspacePath) });
    shown = ["path"];
  } else if (name === undefined) {
    question = t("approval.ask.tool", { tool: title || source.name });
  } else {
    question = t("approval.ask.action", { action: toolActionLabel(t, tool, "action").value });
    if (patch) shown = EDIT_ARGUMENTS;
  }
  const others = Object.entries(args).filter(([key]) => !shown.includes(key));
  return {
    question,
    details,
    command,
    script,
    files: isCompared ? files : [],
    patch,
    replaced: replacement,
    others: !isJSONObject(given)
      ? prettyJSON(given)
      : others.length > 0
        ? prettyJSON(Object.fromEntries(others))
        : undefined,
  };
}

/** The question and its details already say as much. */
const EXPECTED = new Set(["workspaceWrite", "workspaceCommand", "scriptTools"]);

/** Why this has to be asked, where that is not plain from the question. */
export function readRisk(t: Translate, { reasons }: Risk): string[] {
  return reasons
    .filter((reason) => !EXPECTED.has(reason))
    .map((reason) => {
      const key = `approval.reason.${reason}`;
      return isMessageKey(key) ? t(key) : reason;
    });
}

/** What a remembered answer covers. */
export function readCoverage(t: Translate, subject: MatchSubject): string {
  if (subject.kind === "all") return t("approval.preview.all");
  if (subject.kind === "exact") return t(`approval.preview.${subject.field}`);
  return t("approval.preview.glob", { pattern: subject.value });
}

/** The rule that an answer would leave behind. */
export function readRule(
  t: Translate,
  { subject, scope }: NonNullable<ApprovalPreview["rule"]>,
  workspacePath?: string,
): string[] {
  const coverage =
    subject.kind === "exact" && subject.field === "path" && subject.value
      ? t("approval.preview.onlyPath", { path: recordedPath(subject.value, workspacePath) })
      : readCoverage(t, subject);
  const folderOnly = scope === "global" && subject.workspaceId;
  return [coverage, ...(folderOnly ? [t("approval.preview.folderOnly")] : [])];
}
