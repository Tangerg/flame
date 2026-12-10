import { useSyncExternalStore } from "react";
import {
  disposeSymbol,
  retainContributions,
  type Host,
  type HostSnapshot,
  type RetainedContribution,
  type RetainedContributions,
} from "dougong";
import { SnapshotPublisher } from "dougong/advanced";
import type { ExtensionPoint } from "@/extensions/contracts";
import { reportPluginError } from "@/extensions/errors";
const NOTHING: ReadonlyArray<RetainedContribution<never>> = Object.freeze([]);

const EMPTY_NAMES: ReadonlyArray<string> = Object.freeze([]);

let host: Host | undefined;

let installations: { source: HostSnapshot; names: ReadonlyArray<string> } | undefined;

const publication = new SnapshotPublisher(
  () => host,
  (error) => reportPluginError("kernel", "events", error),
);

const views = new Map<string, RetainedContributions<unknown>>();
let diagnostics: Disposable | undefined;

function announce(): void {
  publication.invalidate();
}

function retractViews(): void {
  diagnostics?.[disposeSymbol]();
  diagnostics = undefined;
  for (const view of views.values()) view[disposeSymbol]();
  views.clear();
  installations = undefined;
}

export function publishKernel(next: Host): void {
  retractViews();
  host = next;
  installedSnapshot();
  diagnostics = next.diagnostics.subscribe(() => {
    const previous = installations?.names;
    if (installedSnapshot() !== previous) announce();
  });
  announce();
}

// Leases are released synchronously, so a retracted Host has no remaining readers.
export function retractKernel(owner: Host): void {
  if (host !== owner) return;
  retractViews();
  host = undefined;
  announce();
}

export function publishedKernel(): Host | undefined {
  return publication.view.get();
}

function sortKey(entry: RetainedContribution<unknown>): number {
  return (entry.value as { order?: number } | null)?.order ?? 100;
}

function selectContributions<T>(
  point: ExtensionPoint<T>,
  all: ReadonlyArray<RetainedContribution<T>>,
): RetainedContribution<T>[] {
  const visible =
    point.keying === "multi"
      ? [...all]
      : [...new Map(all.map((entry) => [entry.key, entry])).values()];
  return visible.sort((a, b) => sortKey(a) - sortKey(b));
}

export function retainPoint<T>(owner: Host, point: ExtensionPoint<T>, onChange: () => void) {
  return retainContributions(
    owner.contributions(point.token),
    (entries) => selectContributions(point, entries),
    onChange,
  );
}

export function contributionsTo<T>(
  point: ExtensionPoint<T>,
): ReadonlyArray<RetainedContribution<T>> {
  if (!host) return NOTHING;
  const cached = views.get(point.id);
  if (cached) return cached.get() as ReadonlyArray<RetainedContribution<T>>;
  const view = retainPoint(host, point, announce);
  views.set(point.id, view);
  return view.get();
}

export function subscribeContributions(onChange: () => void): () => void {
  const subscription = publication.view.subscribe(onChange);
  return () => subscription[disposeSymbol]();
}

function installedSnapshot(): ReadonlyArray<string> {
  const source = host?.diagnostics.get();
  if (!source) return EMPTY_NAMES;
  if (installations?.source !== source) {
    const names = [...new Set(source.installations.map((entry) => entry.plugin.name))].sort();
    const prior = installations?.names;
    installations = {
      source,
      names:
        prior?.length === names.length && prior.every((name, index) => name === names[index])
          ? prior
          : Object.freeze(names),
    };
  }
  return installations.names;
}

export function useLoadedPluginNames(): ReadonlyArray<string> {
  return useSyncExternalStore(subscribeContributions, installedSnapshot, () => EMPTY_NAMES);
}

export function useContributions<T>(
  point: ExtensionPoint<T>,
): ReadonlyArray<RetainedContribution<T>> {
  return useSyncExternalStore(
    subscribeContributions,
    () => contributionsTo(point),
    () => NOTHING,
  );
}
