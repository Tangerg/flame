import { quoteOccurrence } from "./quoted-range";

export interface TranscriptSource {
  readonly kind: "message" | "tool";
  readonly sessionId: string;
  readonly itemId: string;
  readonly childRunId?: string;
  readonly occurrence?: number;
}

export const TRANSCRIPT_MESSAGE_ITEM = "data-transcript-message";
export const APPROVAL_ITEMS = "data-approval-items";
export const TRANSCRIPT_TOOL_ITEM = "data-transcript-tool";
export const TRANSCRIPT_SESSION = "data-transcript-session";
const CHILD_RUN = "data-transcript-child-run";

// A folded group takes the keyboard position of the approvals it now represents.
export function settledApprovalFocus(items: string[], label: string) {
  if (!items.length) return;
  return {
    [APPROVAL_ITEMS]: items.join(" "),
    role: "group",
    "aria-label": label,
    tabIndex: -1,
    "data-reading-focus": "follow",
    "data-chrome-focus": "",
  } as const;
}

export function transcriptSourceScope(sessionId: string, childRunId?: string) {
  return { [TRANSCRIPT_SESSION]: sessionId, [CHILD_RUN]: childRunId };
}

function nearest(node: Node, selector: string): Element | null {
  const element = node instanceof Element ? node : node.parentElement;
  const match = element?.closest(selector);
  if (match) return match;
  const root = node.getRootNode();
  return root instanceof ShadowRoot ? nearest(root.host, selector) : null;
}

// Start Tab at the quoted block's own actions, even when the words are in a shadow tree.
export function focusTranscriptPassage(node: Node) {
  const target = nearest(
    node,
    `[data-reading-focus="passage"][tabindex="-1"],[${TRANSCRIPT_SESSION}]`,
  );
  if (!(target instanceof HTMLElement)) return;
  target.focus({ preventScroll: true });
  return target;
}

export function transcriptSourceAt(
  kind: TranscriptSource["kind"],
  origin: Node | { range: StaticRange; text: string },
): TranscriptSource | undefined {
  const attribute = kind === "message" ? TRANSCRIPT_MESSAGE_ITEM : TRANSCRIPT_TOOL_ITEM;
  const selector = `[${attribute}]`;
  const start = nearest(origin instanceof Node ? origin : origin.range.startContainer, selector);
  const end = origin instanceof Node ? start : nearest(origin.range.endContainer, selector);
  const itemId = start?.getAttribute(attribute);
  const scope = start?.closest(`[${TRANSCRIPT_SESSION}]`);
  const sessionId = scope?.getAttribute(TRANSCRIPT_SESSION);
  if (
    !itemId ||
    !sessionId ||
    !scope ||
    !end ||
    end.getAttribute(attribute) !== itemId ||
    end.closest(`[${TRANSCRIPT_SESSION}]`) !== scope
  )
    return;
  const source = {
    kind,
    sessionId,
    itemId,
    childRunId: scope.getAttribute(CHILD_RUN) ?? undefined,
  };
  if (!(origin instanceof Node)) {
    // A prompt can hold several text blocks from the same Item.
    const message = scope.querySelector<HTMLElement>(`[${attribute}="${CSS.escape(itemId)}"]`);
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
  )
    return;
  const sessionId = link.searchParams.get("session");
  const itemId = link.searchParams.get("item");
  const childRunId = link.searchParams.get("child") ?? undefined;
  const value = link.searchParams.get("occurrence");
  const occurrence = value === null ? undefined : Number(value);
  const kind = link.pathname === "/tool" ? "tool" : "message";
  if (
    occurrence !== undefined &&
    (!Number.isSafeInteger(occurrence) || occurrence < 2 || String(occurrence) !== value)
  )
    return;
  if (
    !sessionId ||
    !itemId ||
    link.searchParams.size !== (childRunId ? 3 : 2) + (occurrence ? 1 : 0)
  )
    return;
  return { kind, sessionId, itemId, childRunId, occurrence };
}
