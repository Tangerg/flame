import { useSyncExternalStore } from "react";
import {
  disposeSymbol,
  retainContributions,
  type Host,
  type SnapshotView,
  type RetainedContribution,
  type RetainedContributions,
} from "dougong";
import { batchSnapshotNotifications, SnapshotPublisher } from "dougong/advanced";
import type { ExtensionPoint } from "@/extensions/contracts";
import { reportPluginError } from "@/extensions/errors";

const NOTHING: ReadonlyArray<RetainedContribution<never>> = Object.freeze([]);
const EMPTY_NAMES: ReadonlyArray<string> = Object.freeze([]);

let host: Host | undefined;

function report(error: unknown): void {
  reportPluginError("kernel", "events", error);
}

const publication = new SnapshotPublisher(() => host, report);
const installedNames = new SnapshotPublisher<ReadonlyArray<string>>((previous) => {
  if (!host) return EMPTY_NAMES;
  const entries = host.diagnostics.get().installations;
  const names = [...new Set(entries.map((entry) => entry.plugin.name))].sort();
  return previous?.length === names.length && previous.every((name, index) => name === names[index])
    ? previous
    : Object.freeze(names);
}, report);

const views = new Map<string, RetainedContributions<unknown>>();
let diagnostics: Disposable | undefined;

function announce(): void {
  publication.invalidate();
}

function publish(next: Host | undefined): void {
  diagnostics?.[disposeSymbol]();
  for (const view of views.values()) view[disposeSymbol]();
  views.clear();
  host = next;
  diagnostics = next?.diagnostics.subscribe(() => installedNames.invalidate());
  batchSnapshotNotifications(() => {
    installedNames.invalidate();
    announce();
  });
}

export function publishKernel(next: Host): void {
  publish(next);
}

export function retractKernel(owner: Host): void {
  if (host === owner) publish(undefined);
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
      : [...new Map(all.map((row) => [row.entry.key, row])).values()];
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

function subscribeTo(view: SnapshotView<unknown>) {
  return (onChange: () => void) => {
    const subscription = view.subscribe(onChange);
    return () => subscription[disposeSymbol]();
  };
}

export const subscribeContributions = subscribeTo(publication.view);
const subscribeNames = subscribeTo(installedNames.view);

export function useLoadedPluginNames(): ReadonlyArray<string> {
  return useSyncExternalStore(subscribeNames, installedNames.view.get, () => EMPTY_NAMES);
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
