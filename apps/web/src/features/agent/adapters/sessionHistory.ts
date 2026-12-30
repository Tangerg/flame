import { type FlameClient, type SessionView, withEarlierHistory } from "@flame/runtime-client";
import type { ItemPage } from "@flame/runtime-client/wire";
import type { AgentSessionView } from "@/features/agent/public/sessionView";

function rootOf(page: ItemPage, runId: string) {
  const run = page.runs.find(({ id }) => id === runId);
  if (!run) throw new Error("missing Run for history Item");
  return run.rootRunId;
}

function partialTurn(page: ItemPage) {
  const oldest = page.next && page.items.at(-1);
  if (oldest) return rootOf(page, oldest.runId);
}

/** A turn cut by the page boundary stays together with its children and undelivered inputs. */
export function wholeTurns(page: ItemPage): ItemPage {
  const root = partialTurn(page);
  if (!root) return page;
  const cut = new Set(page.runs.filter((run) => run.rootRunId === root).map(({ id }) => id));
  return {
    ...page,
    items: page.items.filter(({ runId }) => !cut.has(runId)),
    runs: page.runs.filter(({ rootRunId }) => rootRunId !== root),
    inputs: page.inputs.filter(({ delivery }) => delivery.rootRunId !== root),
  };
}

/** Read through the turn at the edge, or an older turn the reader had in view. */
export async function readEarlierTurns(
  client: FlameClient,
  view: SessionView,
  signal?: AbortSignal,
  through = view.items.items.at(-1)?.runId,
): Promise<ItemPage[]> {
  const cursor = view.items.next;
  if (!cursor || !through) return [];
  // A snapshot carries the last settled Run even when the active turn fills
  // the entire window. Only transcript Items establish how far we have read.
  let root: string | undefined;
  const complete = (page: ItemPage) => {
    if (!root) {
      if (!page.items.some(({ runId }) => runId === through)) return false;
      root = rootOf(page, through);
    }
    return partialTurn(page) !== root;
  };
  if (complete(view.items)) return [];

  const { id: sessionId, historyId } = view.info.card.session;
  const pages = client.items.list(
    { sessionId, historyId, cursor, limit: client.maximumPageSize },
    signal,
  );
  const earlier: ItemPage[] = [];
  for await (const page of pages.pages()) {
    earlier.push(page);
    if (complete(page)) break;
  }
  return earlier;
}

/** Reopen the last turn whole, together with every turn already shown of this history. */
export async function readShownTurns(
  client: FlameClient,
  view: SessionView,
  shown: AgentSessionView | undefined,
  signal?: AbortSignal,
): Promise<SessionView> {
  const same = shown?.session?.historyId === view.info.card.session.historyId;
  const oldest = same ? shown.messages.find(({ runId }) => runId !== null) : undefined;
  const through = oldest?.runId ?? view.items.items[0]?.runId;
  return withEarlierHistory(view, ...(await readEarlierTurns(client, view, signal, through)));
}
