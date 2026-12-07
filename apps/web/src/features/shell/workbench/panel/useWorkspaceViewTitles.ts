import { useState, useSyncExternalStore } from "react";
import { useAgent } from "@/features/agent/public/agent";
import { labelText, useLocale, useT } from "@/lib/i18n/index";
import {
  type WorkspaceViewDisplayTitle,
  type WorkspaceViewSpec,
  type WorkspaceViewTitle,
  workspaceViewTitle,
} from "@/features/workspace/public/views";

type ViewTitles = ReadonlyMap<string, WorkspaceViewTitle>;

const noViewTitles: ViewTitles = new Map();

interface RememberedTitles {
  store: string;
  session: string;
  titles: ViewTitles;
}

export function retainOpenViewTitles(
  previous: ViewTitles,
  registered: ViewTitles,
  open: ReadonlySet<string>,
): ViewTitles {
  const next = new Map<string, WorkspaceViewTitle>();
  for (const id of open) {
    const current = registered.get(id);
    const retained = previous.get(id);
    if (
      current &&
      (current.title !== retained?.title ||
        current.localizedTitles !== retained?.localizedTitles ||
        current.sourceTitle !== retained?.sourceTitle)
    ) {
      const { title, localizedTitles, sourceTitle } = current;
      next.set(id, { title, localizedTitles, sourceTitle });
    } else if (retained) {
      next.set(id, retained);
    }
  }
  return next.size === previous.size && [...next].every(([id, title]) => previous.get(id) === title)
    ? previous
    : next;
}

export function useWorkspaceViewTitles(
  registered: ReadonlyMap<string, WorkspaceViewSpec>,
  open: ReadonlySet<string>,
  session: string,
  unavailableTitle: (id: string) => WorkspaceViewTitle | undefined,
): (id: string) => WorkspaceViewDisplayTitle | undefined {
  const agent = useAgent();
  const store = useSyncExternalStore(
    agent.subscribeAgentSessionLifecycle,
    () => agent.getAgentSessionLifecycleSnapshot().storeNamespace,
  );
  const locale = useLocale();
  const t = useT();
  const [remembered, setRemembered] = useState<RememberedTitles | null>(null);
  const sameScope = remembered?.store === store && remembered.session === session;
  const previous = sameScope ? remembered.titles : noViewTitles;
  const titles = store === null ? noViewTitles : retainOpenViewTitles(previous, registered, open);
  // Names belong to open views in this Session and store, even while their renderers reconnect.
  if (titles !== previous || (remembered !== null && !sameScope)) {
    setRemembered(store !== null && titles.size > 0 ? { store, session, titles } : null);
  }
  const addressable = new Map(titles);
  for (const [id, view] of registered) {
    if (view.dock?.group || open.has(id)) addressable.set(id, view);
  }
  for (const id of open) {
    const view = unavailableTitle(id);
    if (view) addressable.set(id, view);
  }
  const labelFor = (view: WorkspaceViewTitle) => labelText(workspaceViewTitle(view, locale), t);
  const compare = (label: string) => label.normalize("NFKC").trim().toLowerCase();
  const sourcesByLabel = new Map<string, string[]>();
  for (const view of addressable.values()) {
    const key = compare(labelFor(view));
    const sources = sourcesByLabel.get(key) ?? [];
    sources.push(view.sourceTitle ?? "Flame");
    sourcesByLabel.set(key, sources);
  }
  return (id) => {
    const view = registered.get(id) ?? addressable.get(id);
    if (!view) return undefined;
    const label = labelFor(view);
    const sources = addressable.has(id) ? sourcesByLabel.get(compare(label)) : undefined;
    if (sources && sources.length > 1) {
      const source = view.sourceTitle ?? "Flame";
      const displaySource = sources.every((name) => name.startsWith("Flame "))
        ? source.slice("Flame ".length)
        : source;
      return { label: `${label} · ${displaySource}`, unqualified: label };
    }
    return { label };
  };
}
