import { prettyJSON } from "@frame/sdk/json";
import { ansiText } from "./terminal-text";

/** A recorded line or entry in the result reader. */
export type Row =
  | { kind: "source"; number: number; body: string }
  | { kind: "located"; location?: string; body?: string }
  | { kind: "entry"; title: string; context?: string; body?: string }
  | { kind: "prose"; body: string }
  | { kind: "notice"; body: string };

/** Show a literal answer unchanged and keep every digit of structured output. */
export function recordedResultText(result: unknown): string {
  return typeof result === "string" ? result : prettyJSON(result);
}

/** Keep blank lines and a trailing newline in the captured source. */
export function sourceRows(source: string): Row[] {
  return source.split("\n").map((body, index) => ({
    kind: "source",
    number: index + 1,
    body,
  }));
}

/** The plain text used for selection and filtering. */
export function rowText(row: Row): string {
  switch (row.kind) {
    case "source":
      return ansiText(row.body);
    case "located":
      return [row.location, row.body && ansiText(row.body)]
        .filter((part) => part !== undefined)
        .join("\n");
    case "entry":
      return [row.title, row.context, row.body]
        .filter((part) => part !== undefined)
        .join("\n");
    case "prose":
    case "notice":
      return row.body;
  }
}
