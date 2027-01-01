import { closestReadingPassage } from "@flame/ui";
import { quoteOccurrence } from "./quoted-range";

export interface TranscriptSource {
  readonly kind: "message" | "tool";
  readonly sessionId: string;
  readonly itemId: string;
  readonly childRunId?: string;
  readonly occurrence?: number;
}

const ITEM = { message: "data-transcript-message", tool: "data-transcript-tool" };
const SESSION = "data-transcript-session";
const CHILD_RUN = "data-transcript-child-run";

/** Marks a part of a conversation with where it comes from. */
export function transcriptSourceScope(sessionId: string, childRunId?: string) {
  return { [SESSION]: sessionId, [CHILD_RUN]: childRunId };
}

export function closestTranscriptSource(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>(`[${SESSION}]`);
}

/** Marks where a conversation shows an Item. */
export function transcriptItemMarker(kind: TranscriptSource["kind"], itemId: string | undefined) {
  return { [ITEM[kind]]: itemId };
}

export function transcriptItemIn(
  place: Element,
  { kind, itemId }: Pick<TranscriptSource, "kind" | "itemId">,
) {
  return place.querySelector<HTMLElement>(`[${ITEM[kind]}="${CSS.escape(itemId)}"]`);
}

// The words can be in a shadow tree, and what they belong to is around it.
function around<T extends Element>(node: Node, find: (element: Element) => T | null): T | null {
  const element = node instanceof Element ? node : node.parentElement;
  const match = element && find(element);
  if (match) return match;
  const root = node.getRootNode();
  return root instanceof ShadowRoot ? around(root.host, find) : null;
}

/** Starts Tab at the quoted block's own actions. */
export function focusTranscriptPassage(node: Node) {
  const target = around(
    node,
    (element) => closestReadingPassage(element) ?? closestTranscriptSource(element),
  );
  target?.focus({ preventScroll: true });
  return target;
}

export function transcriptSourceAt(
  kind: TranscriptSource["kind"],
  origin: Node | { range: StaticRange; text: string },
): TranscriptSource | undefined {
  const attribute = ITEM[kind];
  const itemAround = (node: Node) => around(node, (element) => element.closest(`[${attribute}]`));
  const start = itemAround(origin instanceof Node ? origin : origin.range.startContainer);
  const end = origin instanceof Node ? start : itemAround(origin.range.endContainer);
  const itemId = start?.getAttribute(attribute);
  const scope = start && closestTranscriptSource(start);
  const sessionId = scope?.getAttribute(SESSION);
  if (
    !itemId ||
    !sessionId ||
    !scope ||
    !end ||
    end.getAttribute(attribute) !== itemId ||
    closestTranscriptSource(end) !== scope
  ) {
    return;
  }
  const source = {
    kind,
    sessionId,
    itemId,
    childRunId: scope.getAttribute(CHILD_RUN) ?? undefined,
  };
  if (!(origin instanceof Node)) {
    // A prompt can hold several text blocks from the same Item.
    const message = transcriptItemIn(scope, source);
    const occurrence = message && quoteOccurrence(message, origin.text, origin.range);
    if (occurrence && occurrence > 1) return { ...source, occurrence };
  }
  return source;
}

export function transcriptSourceHref({
  kind,
  sessionId,
  itemId,
  childRunId,
  occurrence,
}: TranscriptSource) {
  const address = new URLSearchParams({ session: sessionId, item: itemId });
  if (childRunId) address.set("child", childRunId);
  if (occurrence) address.set("occurrence", String(occurrence));
  return `flame://transcript/${kind}?${address}`;
}

export function readTranscriptSource(link: URL): TranscriptSource | undefined {
  if (
    link.protocol !== "flame:" ||
    link.host !== "transcript" ||
    link.username ||
    link.password ||
    link.hash ||
    (link.pathname !== "/message" && link.pathname !== "/tool")
  ) {
    return;
  }
  const sessionId = link.searchParams.get("session");
  const itemId = link.searchParams.get("item");
  const childRunId = link.searchParams.get("child") ?? undefined;
  const value = link.searchParams.get("occurrence");
  const occurrence = value === null ? undefined : Number(value);
  const kind = link.pathname === "/tool" ? "tool" : "message";
  if (
    occurrence !== undefined &&
    (!Number.isSafeInteger(occurrence) || occurrence < 2 || String(occurrence) !== value)
  ) {
    return;
  }
  if (
    !sessionId ||
    !itemId ||
    link.searchParams.size !== (childRunId ? 3 : 2) + (occurrence ? 1 : 0)
  ) {
    return;
  }
  return { kind, sessionId, itemId, childRunId, occurrence };
}
