import type { CapturedToolResult, Translate } from "@flame/component-sdk";
import { parseJSON, prettyJSON, stringifyJSON } from "@frame/sdk/json";
import { sourceRows, type Row } from "@flame/component-sdk/recorded-result";

export type ResultContent =
  | {
      kind: "rows";
      label: string;
      rows: Row[];
      continues?: boolean;
      notice?: string;
      emptyMessage?: string;
    }
  | { kind: "output"; text: string }
  | { kind: "changes"; changes: Record<string, unknown>[] };

function record(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}
function parsed(
  value: string,
  decode: (value: string) => unknown = JSON.parse,
): Record<string, unknown> {
  try {
    return record(decode(value));
  } catch {
    return {};
  }
}
export function text(value: unknown): string {
  return String(value ?? "");
}

function proseRows(body: string): Row[] {
  return [{ kind: "prose", body }];
}

interface SkillPage {
  content?: string;
  skills?: { name: string; description: string }[];
  next_cursor?: { offset: number; snapshot: string };
}

function skillPage(
  source: string,
  member: "content" | "skills",
): SkillPage | undefined {
  const page = parsed(source);
  if (
    !Object.hasOwn(page, member) ||
    Object.keys(page).some((key) => key !== member && key !== "next_cursor")
  )
    return undefined;
  if (member === "content" && typeof page.content !== "string")
    return undefined;
  if (
    member === "skills" &&
    (!Array.isArray(page.skills) ||
      !page.skills.every((skill) => {
        const value = record(skill);
        return (
          Object.keys(value).length === 2 &&
          typeof value.name === "string" &&
          typeof value.description === "string"
        );
      }))
  )
    return undefined;
  if (page.next_cursor !== undefined) {
    const cursor = record(page.next_cursor);
    if (
      Object.keys(cursor).length !== 2 ||
      typeof cursor.offset !== "number" ||
      !Number.isSafeInteger(cursor.offset) ||
      cursor.offset <= 0 ||
      typeof cursor.snapshot !== "string" ||
      !/^[0-9a-f]{64}$/i.test(cursor.snapshot)
    )
      return undefined;
  }
  return page as SkillPage;
}

function skillPageRows(page: SkillPage, rows: Row[]): Row[] {
  return page.next_cursor
    ? [
        ...rows,
        {
          kind: "located",
          location: "next_cursor",
          body: JSON.stringify(page.next_cursor, null, 2),
        },
      ]
    : rows;
}

type Renderer = (
  source: string,
  tool: CapturedToolResult,
  t: Translate,
) => ResultContent;

function resultRows(source: string, t: Translate): ResultContent {
  return { kind: "rows", label: t("caption.result"), rows: sourceRows(source) };
}

const outputRenderer: Renderer = (source) => ({ kind: "output", text: source });

const sourceRenderer: Renderer = (source, _tool, t) => resultRows(source, t);

function skillDocumentRenderer(
  label: string,
  rowsOf: (body: string) => Row[],
): Renderer {
  return (source, _tool, t) => {
    const page = skillPage(source, "content");
    const rows = rowsOf(page?.content ?? source);
    return {
      kind: "rows",
      label: t(label),
      rows: page ? skillPageRows(page, rows) : rows,
      continues: page?.next_cursor !== undefined,
    };
  };
}

const listSkills: Renderer = (source, _tool, t) => {
  const page = skillPage(source, "skills");
  return {
    kind: "rows",
    label: t("caption.skills"),
    rows: page
      ? skillPageRows(
          page,
          page.skills!.map((skill) => ({
            kind: "entry",
            title: skill.name,
            body: skill.description,
          })),
        )
      : sourceRows(source),
    continues: page?.next_cursor !== undefined,
    emptyMessage: t("skills.empty"),
  };
};

// A shape-selected result renders by the shape its tool declared; member
// names alone never decide what a result means.
const declaredShape: Renderer = (source, tool, t) => {
  const result = parsed(source);
  switch (tool.resultShape) {
    case "patch":
      if (Array.isArray(result.changes))
        return { kind: "changes", changes: result.changes.map(record) };
      break;
    case "search": {
      const content = searchContent(result, t);
      if (content) return content;
      break;
    }
    case "command":
      if (typeof result.output === "string")
        return resultRows(result.output, t);
      break;
  }
  return resultRows(source, t);
};

// Keyed by the component ids the package declares; a declared id without an
// entry renders by its tool's result shape.
const RENDERERS: Readonly<Record<string, Renderer>> = {
  shell: outputRenderer,
  "read-shell-output": outputRenderer,
  read: (source, tool, t) => ({
    kind: "rows",
    label: t("caption.source"),
    rows: sourceRows(source, tool.range?.start ?? 1),
  }),
  "ask-user": (source, _tool, t) => ({
    kind: "rows",
    label: t("caption.answer"),
    rows: proseRows(source),
  }),
  "load-skill": skillDocumentRenderer("caption.instructions", proseRows),
  "read-skill-resource": skillDocumentRenderer("caption.result", (body) =>
    sourceRows(body),
  ),
  "list-skills": listSkills,
  "search-tools": (source, _tool, t) => {
    const { message } = parsed(source);
    return typeof message === "string" && message
      ? { kind: "rows", label: t("caption.results"), rows: proseRows(message) }
      : resultRows(source, t);
  },
  "read-tool-result": sourceRenderer,
  "stop-shell": sourceRenderer,
  "propose-skill": sourceRenderer,
  "delegate-task": sourceRenderer,
  "run-script": (source, _tool, t) =>
    scriptContent(parsed(source, parseJSON), source, t),
};

export function resultContent(
  renderer: string,
  tool: CapturedToolResult,
  t: Translate,
): ResultContent {
  const render = Object.hasOwn(RENDERERS, renderer)
    ? RENDERERS[renderer]!
    : declaredShape;
  return render(tool.result ?? "", tool, t);
}

const SCRIPT_CALL_STATUSES = new Set([
  "succeeded",
  "failed",
  "rejected",
  "unconfirmed",
  "notDispatched",
]);

// Each row is one Tool call the script really made, in request order; the
// status word stays in the title so find can filter by outcome.
function scriptContent(
  result: Record<string, unknown>,
  source: string,
  t: Translate,
): ResultContent {
  if (typeof result.output !== "string" || !Array.isArray(result.calls))
    return {
      kind: "rows",
      label: t("caption.result"),
      rows: sourceRows(source),
    };
  const status = text(result.status);
  const entries: unknown[] = result.calls;
  const calls: Row[] = entries.map((entry) => {
    const call = record(entry);
    const callStatus = text(call.status);
    const outcome = SCRIPT_CALL_STATUSES.has(callStatus)
      ? t(`script.call.${callStatus}`)
      : callStatus;
    const body =
      typeof call.error === "string"
        ? call.error
        : call.result !== undefined
          ? typeof call.result === "string"
            ? call.result
            : prettyJSON(call.result)
          : typeof call.omittedBytes === "number"
            ? t("script.call.omitted", { bytes: call.omittedBytes })
            : undefined;
    return {
      kind: "entry",
      title: `${text(call.tool)} · ${outcome}`,
      context:
        [
          typeof call.source === "string" ? call.source : undefined,
          call.arguments === undefined
            ? undefined
            : stringifyJSON(call.arguments),
        ]
          .filter((part) => part !== undefined)
          .join("\n") || undefined,
      body,
    };
  });
  const counts = [...SCRIPT_CALL_STATUSES]
    .map((callStatus) => {
      const count = entries.filter(
        (call) => record(call).status === callStatus,
      ).length;
      return count ? `${t(`script.call.${callStatus}`)} ${count}` : "";
    })
    .filter((part) => part !== "")
    .join(" · ");
  return {
    kind: "rows",
    label: t("caption.script"),
    notice:
      [
        status === "completed" ? "" : t(`script.status.${status}`),
        text(result.error),
        counts,
      ]
        .filter((part) => part !== "")
        .join("\n") || undefined,
    rows: [
      {
        kind: "located",
        location: t("caption.output"),
        body: result.output === "" ? t("script.empty") : result.output,
      },
      ...calls,
    ],
  };
}

function searchContent(
  result: Record<string, unknown>,
  t: Translate,
): ResultContent | undefined {
  if (!Array.isArray(result.hits)) return undefined;
  return {
    kind: "rows",
    label: t("caption.matches"),
    notice:
      result.complete === false
        ? t("search.partial", {
            total: text(result.total),
            remaining: text(record(result.coverage).remainingPaths),
            skipped: text(record(result.coverage).skippedFiles),
          })
        : result.truncated === true
          ? t("search.truncated", {
              shown: result.hits.length,
              total: text(result.total),
            })
          : undefined,
    rows: result.hits.map((hit) => {
      const value = record(hit);
      return {
        kind: "located",
        location: `${text(value.path)}${value.lineNumber === undefined ? "" : `:${text(value.lineNumber)}`}`,
        body: value.snippet === undefined ? undefined : text(value.snippet),
      };
    }),
  };
}
