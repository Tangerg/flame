import type { CapturedToolResult, Translate } from "@flame/component-sdk";
import { isJSONObject, prettyJSON, stringifyJSON } from "@frame/sdk/json";
import {
  recordedResultText,
  sourceRows,
  type Row,
} from "@flame/component-sdk/recorded-result";

type ResultContent =
  | {
      kind: "rows";
      label: string;
      rows: Row[];
      continues?: boolean;
      notice?: string;
      emptyMessage?: string;
    }
  | { kind: "output"; text: string };

function record(value: unknown): Record<string, unknown> {
  return isJSONObject(value) ? value : {};
}
function text(value: unknown): string {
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
  result: unknown,
  member: "content" | "skills",
): SkillPage | undefined {
  const page = record(result);
  if (
    !Object.hasOwn(page, member) ||
    Object.keys(page).some((key) => key !== member && key !== "next_cursor")
  ) {
    return undefined;
  }
  if (member === "content" && typeof page.content !== "string") {
    return undefined;
  }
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
  ) {
    return undefined;
  }
  if (page.next_cursor !== undefined) {
    const cursor = record(page.next_cursor);
    if (
      Object.keys(cursor).length !== 2 ||
      typeof cursor.offset !== "number" ||
      !Number.isSafeInteger(cursor.offset) ||
      cursor.offset <= 0 ||
      typeof cursor.snapshot !== "string" ||
      !/^[0-9a-f]{64}$/i.test(cursor.snapshot)
    ) {
      return undefined;
    }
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
          body: prettyJSON(page.next_cursor),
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
  return (source, tool, t) => {
    const page = skillPage(tool.result, "content");
    const rows = rowsOf(page?.content ?? source);
    return {
      kind: "rows",
      label: t(label),
      rows: page ? skillPageRows(page, rows) : rows,
      continues: page?.next_cursor !== undefined,
    };
  };
}

const listSkills: Renderer = (source, tool, t) => {
  const page = skillPage(tool.result, "skills");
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

const RENDERERS: Readonly<Record<string, Renderer>> = {
  shell: outputRenderer,
  "shape-command": outputRenderer,
  "read-shell-output": outputRenderer,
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
  "search-tools": (source, tool, t) => {
    const { message } = record(tool.result);
    return typeof message === "string" && message
      ? { kind: "rows", label: t("caption.results"), rows: proseRows(message) }
      : resultRows(source, t);
  },
  "read-tool-result": sourceRenderer,
  "propose-skill": sourceRenderer,
  "run-script": (source, tool, t) =>
    scriptContent(record(tool.result), source, t),
};

/** Build the selected reader from the captured value and keep its source for copy. */
export function resultContent(
  renderer: string,
  tool: CapturedToolResult,
  t: Translate,
) {
  const render = Object.hasOwn(RENDERERS, renderer)
    ? RENDERERS[renderer]!
    : sourceRenderer;
  const source = recordedResultText(tool.result);
  const content = render(source, tool, t);
  return content.kind === "output" ? content : { ...content, source };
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
  if (typeof result.output !== "string" || !Array.isArray(result.calls)) {
    return {
      kind: "rows",
      label: t("caption.result"),
      rows: sourceRows(source),
    };
  }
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
          ? recordedResultText(call.result)
          : typeof call.omittedBytes === "number"
            ? t("script.call.omitted", { bytes: call.omittedBytes })
            : undefined;
    return {
      kind: "entry",
      title: `${text(call.tool)} · ${outcome}`,
      context:
        call.arguments === undefined
          ? undefined
          : stringifyJSON(call.arguments),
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
