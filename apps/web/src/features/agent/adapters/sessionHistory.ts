import { type FlameClient, type SessionView, withEarlierHistory } from "@flame/runtime-client";
import type { ItemPage } from "@flame/runtime-client/wire";
import type { AgentSessionView } from "@/features/agent/public/sessionView";

/** The most that the Runtime gives at once. Its bytes bound a page as well. */
export const HISTORY_PAGE = 500;

/** The turns that were read whole. A page may end inside one, which waits for the rest of it. */
export function wholeTurns(page: ItemPage): ItemPage {
  const oldest = page.next && page.items.at(-1);
  if (!oldest) return page;
  const root = page.runs.find(({ id }) => id === oldest.runId)?.rootRunId;
  const cut = new Set(page.runs.filter((run) => run.rootRunId === root).map(({ id }) => id));
  return {
    ...page,
    items: page.items.filter(({ runId }) => !cut.has(runId)),
    runs: page.runs.filter(({ id }) => !cut.has(id)),
  };
}

const firstItem = ({ items }: SessionView) => wholeTurns(items).items.at(-1)?.id;

/** The view with at least one more whole turn before it. */
export async function readEarlierTurns(
  client: FlameClient,
  view: SessionView,
  signal?: AbortSignal,
): Promise<SessionView> {
  const { id: sessionId, historyId } = view.info.card.session;
  const first = firstItem(view);
  let read = view;
  while (read.items.next && firstItem(read) === first) {
    const cursor = read.items.next;
    const page = await client.items.list(
      { sessionId, historyId, order: "desc", cursor, limit: HISTORY_PAGE },
      signal,
    );
    if (page.next === cursor) throw new Error("session history page repeated its cursor");
    read = withEarlierHistory(read, page);
  }
  return read;
}

/**
 * The view with its last turn whole, however long that is, and with every turn that was
 * shown of this history before. A reader may be at any of them.
 */
export async function readShownTurns(
  client: FlameClient,
  view: SessionView,
  shown: AgentSessionView | undefined,
  signal?: AbortSignal,
): Promise<SessionView> {
  const isSame = shown?.session?.historyId === view.info.card.session.historyId;
  const [oldest] = isSame ? shown.runsById.keys() : [];
  const reaches = ({ items }: SessionView) => {
    const { runs } = wholeTurns(items);
    return oldest ? runs.some(({ id }) => id === oldest) : runs.length > 0;
  };
  let read = view;
  while (read.items.next && !reaches(read)) {
    read = await readEarlierTurns(client, read, signal);
  }
  return read;
}
