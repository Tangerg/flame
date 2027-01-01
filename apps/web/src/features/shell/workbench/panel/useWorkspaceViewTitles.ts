import { useState, useSyncExternalStore } from "react";
import { distinctPathSuffixes } from "@flame/ui/distinct-names";
import { useAgent } from "@/features/agent/public/agent";
import { labelText, useLocale, useT } from "@/lib/i18n/index";
import { splitFilePath } from "@/lib/path";
import {
  type WorkspaceViewDisplayTitle,
  type WorkspaceViewSpec,
  type WorkspaceViewTitle,
  describeWorkspaceViews,
  workspaceViewTitle,
} from "@/features/workspace/public/views";

type ViewTitles = ReadonlyMap<string, WorkspaceViewTitle>;

const noViewTitles: ViewTitles = new Map();

interface RememberedTitles {
  store: string;
  conversationKey: string;
  titles: ViewTitles;
}

export function workspaceFileViewTitles(paths: Iterable<string>): ViewTitles {
  const titles = new Map<string, WorkspaceViewTitle>();
  for (const [path, suffix] of distinctPathSuffixes(paths)) {
    const { name, directory } = splitFilePath(path);
    const sourceTitle = splitFilePath(suffix).directory || splitFilePath(directory).name || ".";
    titles.set(path, { title: { text: name }, sourceTitle });
  }
  return titles;
}

function retainOpenViewTitles(
  previous: ViewTitles,
  registered: ViewTitles,
  open: ReadonlySet<string>,
): ViewTitles {
  const next = new Map<string, WorkspaceViewTitle>();
  for (const id of open) {
    const current = registered.get(id);
    const retained = previous.get(id);
    const sameLabel =
      current?.title === retained?.title ||
      (typeof current?.title === "object" &&
        typeof retained?.title === "object" &&
        current.title.text === retained.title.text);
    if (
      current &&
      (!sameLabel ||
        current.localizedTitles !== retained?.localizedTitles ||
        current.sourceTitle !== retained?.sourceTitle ||
        current.localizedSourceTitles !== retained?.localizedSourceTitles)
    ) {
      const { title, localizedTitles, sourceTitle, localizedSourceTitles } = current;
      next.set(id, { title, localizedTitles, sourceTitle, localizedSourceTitles });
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
  conversationKey: string,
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
  const sameScope = remembered?.store === store && remembered.conversationKey === conversationKey;
  const previous = sameScope ? remembered.titles : noViewTitles;
  const titles = store === null ? noViewTitles : retainOpenViewTitles(previous, registered, open);
  // Names belong to open views of this conversation and store, even while their renderers reconnect.
  if (titles !== previous || (remembered !== null && !sameScope)) {
    setRemembered(store !== null && titles.size > 0 ? { store, conversationKey, titles } : null);
  }
  const addressable = new Map(titles);
  for (const [id, view] of registered) {
    if (view.dock?.offer || open.has(id)) addressable.set(id, view);
  }
  for (const id of open) {
    const view = unavailableTitle(id);
    if (view) addressable.set(id, view);
  }
  const labelFor = (view: WorkspaceViewTitle) => labelText(workspaceViewTitle(view, locale), t);
  const describe = describeWorkspaceViews(addressable.values(), locale, t);
  return (id) => {
    const view = registered.get(id) ?? addressable.get(id);
    if (!view) return undefined;
    return addressable.has(id) ? describe(view) : { label: labelFor(view) };
  };
}
