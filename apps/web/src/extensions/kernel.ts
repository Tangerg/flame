import { useSyncExternalStore } from "react";
import { computed, signal, type Readable } from "@dougongjs/reactive";
import type { ContributionEntry, Host } from "dougong";
import type { ExtensionPoint } from "@/extensions/contracts";

type Contributions<T> = ReadonlyArray<ContributionEntry<T>>;

const NOTHING: Contributions<never> = Object.freeze([]);
const EMPTY_NAMES: ReadonlyArray<string> = Object.freeze([]);

const [kernel, setKernel, latestKernel] = signal<Host | undefined>(undefined);

export function publishKernel(host: Host): void {
  setKernel(host);
}

export function retractKernel(host: Host): void {
  if (latestKernel() === host) setKernel(undefined);
}

const pluginNames = computed<ReadonlyArray<string>>(() => {
  const installations = kernel.get()?.diagnostics.get().installations;
  if (!installations) return EMPTY_NAMES;
  return Object.freeze([...new Set(installations.map(({ pluginName }) => pluginName))].sort());
});

function sortKey({ value }: ContributionEntry<unknown>): number {
  return (value as { order?: number } | null)?.order ?? 100;
}

function selectContributions<T>(point: ExtensionPoint<T>, all: Contributions<T>): Contributions<T> {
  const visible =
    point.keying === "multi" ? [...all] : [...new Map(all.map((row) => [row.key, row])).values()];
  return Object.freeze(visible.sort((a, b) => sortKey(a) - sortKey(b)));
}

const views = new Map<string, Readable<Contributions<unknown>>>();

// The view of a point outlives any one kernel, so readers subscribe to it once.
export function contributionsTo<T>(point: ExtensionPoint<T>): Readable<Contributions<T>> {
  const known = views.get(point.id);
  if (known) return known as Readable<Contributions<T>>;
  const view = computed<Contributions<T>>(() => {
    const host = kernel.get();
    return host ? selectContributions(point, host.contributions(point.token).get()) : NOTHING;
  });
  views.set(point.id, view);
  return view;
}

export function useLoadedPluginNames(): ReadonlyArray<string> {
  return useSyncExternalStore(pluginNames.subscribe, pluginNames.get, () => EMPTY_NAMES);
}

export function useContributions<T>(point: ExtensionPoint<T>): Contributions<T> {
  const view = contributionsTo(point);
  return useSyncExternalStore(view.subscribe, view.get, () => NOTHING);
}
