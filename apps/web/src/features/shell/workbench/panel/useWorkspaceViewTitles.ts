import { useState, useSyncExternalStore } from "react";
import { useAgent } from "@/features/agent/public/agent";
import { labelText, useLocale, useT } from "@/lib/i18n/index";
import { type WorkspaceViewTitle, workspaceViewTitle } from "@/features/workspace/public/views";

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
      (current.title !== retained?.title || current.localizedTitles !== retained?.localizedTitles)
    ) {
      next.set(id, { title: current.title, localizedTitles: current.localizedTitles });
    } else if (retained) {
      next.set(id, retained);
    }
  }
  return next.size === previous.size && [...next].every(([id, title]) => previous.get(id) === title)
    ? previous
    : next;
}

export function useWorkspaceViewTitles(
  registered: ViewTitles,
  open: ReadonlySet<string>,
  session: string,
): (id: string) => string | undefined {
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
  return (id) => {
    const view = registered.get(id) ?? titles.get(id);
    return view ? labelText(workspaceViewTitle(view, locale), t) : undefined;
  };
}
