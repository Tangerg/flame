import { useMemo } from "react";
import {
  type ToolResultComponentProps,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import {
  RecordedRows,
  recordedResultText,
  sourceRows,
  type Row,
} from "@flame/component-sdk/recorded-result";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

function record(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

const WEB_PAGE_MEMBERS = new Set([
  "snapshot_id",
  "url",
  "format",
  "content",
  "offset",
  "total_runes",
  "next_offset",
]);
const WEB_PAGE_FORMATS = new Set(["markdown", "html", "text"]);

function isRuneOffset(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

// A page is one window of its snapshot: it ends where the next page starts, or
// at the snapshot's end when there is no next page.
function continuesSnapshot(
  offset: number,
  content: string,
  totalRunes: number,
  nextOffset: unknown,
): boolean {
  const end = offset + Array.from(content).length;
  if (end > totalRunes) return false;
  if (nextOffset === undefined) return end === totalRunes;
  return (
    isRuneOffset(nextOffset) &&
    nextOffset === end &&
    nextOffset > offset &&
    nextOffset < totalRunes
  );
}

function webPage(page: Record<string, unknown>) {
  const {
    snapshot_id: snapshotId,
    url,
    format,
    content,
    offset,
    total_runes: totalRunes,
    next_offset: nextOffset,
  } = page;
  if (
    Object.keys(page).some((key) => !WEB_PAGE_MEMBERS.has(key)) ||
    typeof snapshotId !== "string" ||
    !/^[0-9a-f]{64}$/.test(snapshotId) ||
    typeof url !== "string" ||
    !url ||
    typeof format !== "string" ||
    !WEB_PAGE_FORMATS.has(format) ||
    typeof content !== "string" ||
    !isRuneOffset(offset) ||
    !isRuneOffset(totalRunes) ||
    totalRunes < offset ||
    !continuesSnapshot(offset, content, totalRunes, nextOffset)
  ) {
    return undefined;
  }
  return {
    snapshotId,
    url,
    format,
    content,
    offset,
    totalRunes,
    ...(typeof nextOffset === "number" ? { nextOffset } : {}),
  };
}

function httpContent(value: unknown): string | undefined {
  const content = record(value);
  if (Object.keys(content).length !== 2 || typeof content.data !== "string") {
    return undefined;
  }
  if (content.encoding === "utf8") return content.data;
  if (content.encoding === "base64") return `base64: ${content.data}`;
  return undefined;
}

const HTTP_RESPONSE_MEMBERS = new Set([
  "status",
  "duration",
  "truncated",
  "headers",
  "body",
]);

// Each recorded header value is its own line, in the order the response had them.
function httpHeaderLines(value: unknown): string[] | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    return undefined;
  }
  const lines: string[] = [];
  for (const [name, values] of Object.entries(value)) {
    if (!Array.isArray(values) || values.length === 0) return undefined;
    for (const entry of values) {
      const content = httpContent(entry);
      if (content === undefined) return undefined;
      lines.push(`${name}: ${content}`);
    }
  }
  return lines;
}

function httpResponseRow(
  response: Record<string, unknown>,
  t: Translate,
): Row | undefined {
  const { status, duration, truncated } = response;
  if (
    Object.keys(response).some((key) => !HTTP_RESPONSE_MEMBERS.has(key)) ||
    typeof status !== "number" ||
    !Number.isInteger(status) ||
    typeof duration !== "string" ||
    (truncated !== undefined && typeof truncated !== "boolean")
  ) {
    return undefined;
  }
  const body = httpContent(response.body);
  if (body === undefined) return undefined;
  const headers =
    response.headers === undefined ? [] : httpHeaderLines(response.headers);
  if (!headers) return undefined;
  return {
    kind: "located",
    location: `${status} ${duration}${truncated ? ` · ${t("http.truncated")}` : ""}`,
    body: headers.length ? `${headers.join("\n")}\n\n${body}` : body,
  };
}

interface Reading {
  label: string;
  rows: Row[];
  continues?: boolean;
}

function documentRows(response: Record<string, unknown>): Reading | undefined {
  const page = webPage(response);
  if (!page) return;
  const position = {
    snapshot_id: page.snapshotId,
    offset: page.offset,
    total_runes: page.totalRunes,
    ...(page.nextOffset === undefined ? {} : { next_offset: page.nextOffset }),
  };
  return {
    label: page.format,
    continues: page.nextOffset !== undefined,
    rows: [
      { kind: "located", location: page.url, body: page.content },
      {
        kind: "located",
        location: Object.keys(position).join(" / "),
        body: JSON.stringify(position, null, 2),
      },
    ],
  };
}

const SEARCH_FIELDS = new Set([
  "title",
  "url",
  "source",
  "snippet",
  "published_time",
  "favicon_url",
]);

function searchRows(
  result: Record<string, unknown>,
  t: Translate,
): Reading | undefined {
  if (
    !Array.isArray(result.results) ||
    (result.query !== undefined && typeof result.query !== "string") ||
    Object.keys(result).some((key) => key !== "query" && key !== "results")
  ) {
    return;
  }
  const rows: Row[] = [];
  for (const hit of result.results) {
    const value = record(hit);
    if (
      typeof value.url !== "string" ||
      !value.url ||
      Object.entries(value).some(
        ([key, field]) => !SEARCH_FIELDS.has(key) || typeof field !== "string",
      )
    ) {
      return;
    }
    const title = typeof value.title === "string" ? value.title.trim() : "";
    const context = [
      title && title !== value.url ? value.url : undefined,
      value.source,
      value.published_time,
    ]
      .filter((part) => part !== undefined)
      .join("\n");
    rows.push({
      kind: "entry",
      title: title || value.url,
      context: context || undefined,
      body: typeof value.snippet === "string" ? value.snippet : undefined,
    });
  }
  return { label: t("caption.results"), rows };
}

function readResponse(
  component: string,
  response: Record<string, unknown>,
  t: Translate,
): Reading | undefined {
  switch (component) {
    case "http-request": {
      const row = httpResponseRow(response, t);
      return row && { label: t("caption.response"), rows: [row] };
    }
    case "web-fetch":
    case "web-read-page":
      return documentRows(response);
    case "web-search":
      return searchRows(response, t);
    default:
      return;
  }
}

/** Read the retained web response without requesting its URL. */
export function WebResult({ context, locale }: ToolResultComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const result = context.toolResult?.result;
  const component = context.component.componentId;
  const { source, reading } = useMemo(() => {
    if (result === undefined) {
      throw new Error("A recorded Web result is required");
    }
    const source = recordedResultText(result);
    const reading: Reading = readResponse(component, record(result), t) ?? {
      label: t("caption.result"),
      rows: sourceRows(source),
    };
    return { source, reading };
  }, [component, result, t]);
  return (
    <RecordedRows
      label={reading.label}
      recorded={reading.rows}
      continues={reading.continues}
      source={source}
      locale={locale}
    />
  );
}
