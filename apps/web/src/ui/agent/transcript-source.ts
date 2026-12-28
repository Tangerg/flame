export interface TranscriptSource {
  readonly kind: "message" | "tool";
  readonly sessionId: string;
  readonly itemId: string;
  readonly childRunId?: string;
}

export const TRANSCRIPT_MESSAGE_ITEM = "data-transcript-message";
export const SETTLED_APPROVAL_SLOT = "approval-settled";
export const TRANSCRIPT_TOOL_ITEM = "data-transcript-tool";
export const TRANSCRIPT_SESSION = "data-transcript-session";
const CHILD_RUN = "data-transcript-child-run";

export function transcriptSourceScope(sessionId: string, childRunId?: string) {
  return { [TRANSCRIPT_SESSION]: sessionId, [CHILD_RUN]: childRunId };
}

function nearest(node: Node, attribute: string): Element | null {
  const element = node instanceof Element ? node : node.parentElement;
  const match = element?.closest(`[${attribute}]`);
  if (match) return match;
  const root = node.getRootNode();
  return root instanceof ShadowRoot ? nearest(root.host, attribute) : null;
}

export function transcriptSourceAt(
  kind: TranscriptSource["kind"],
  startNode: Node,
  endNode: Node = startNode,
): TranscriptSource | undefined {
  const attribute = kind === "message" ? TRANSCRIPT_MESSAGE_ITEM : TRANSCRIPT_TOOL_ITEM;
  const start = nearest(startNode, attribute);
  const end = nearest(endNode, attribute);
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
  return { kind, sessionId, itemId, childRunId: scope.getAttribute(CHILD_RUN) ?? undefined };
}

export function transcriptSourceHref({ kind, sessionId, itemId, childRunId }: TranscriptSource) {
  const address = new URLSearchParams({ session: sessionId, item: itemId });
  if (childRunId) address.set("child", childRunId);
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
  if (!sessionId || !itemId || link.searchParams.size !== (childRunId ? 3 : 2)) return;
  return { kind: link.pathname === "/tool" ? "tool" : "message", sessionId, itemId, childRunId };
}
