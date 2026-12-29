import { useMemo } from "react";
import type { ContributionEntry } from "dougong";
import type { ExtensionPoint } from "@/extensions/contracts";
import { contributionsTo, useContributions } from "@/extensions/kernel";
type Entries<T> = ReadonlyArray<ContributionEntry<T>>;

function derived<T, V>(build: (entries: Entries<T>) => V): (entries: Entries<T>) => V {
  const cache = new WeakMap<object, V>();
  return (entries) => {
    const cached = cache.get(entries);
    if (cached !== undefined) return cached;
    const value = build(entries);
    cache.set(entries, value);
    return value;
  };
}

const valuesOf = derived(<T>(entries: Entries<T>) => entries.map((e) => e.value));

export const contributionsByKey = derived(
  <T>(rows: Entries<T>): ReadonlyMap<string, ContributionEntry<T>> =>
    new Map(rows.map((row) => [row.key, row])),
);

function normalized<T>(point: ExtensionPoint<T>, key: string): string {
  return point.normalizeKey ? point.normalizeKey(key) : key;
}

export function lookupExtensionPoint<T>(point: ExtensionPoint<T>): T[] {
  return valuesOf(contributionsTo(point).get()) as T[];
}

export function useExtensionPoint<T>(point: ExtensionPoint<T>): T[] {
  const entries = useContributions(point);
  return useMemo(() => valuesOf(entries) as T[], [entries]);
}

export function lookupExtensionByKey<T>(point: ExtensionPoint<T>, key: string): T | undefined {
  return contributionsByKey(contributionsTo(point).get()).get(normalized(point, key))?.value;
}

export function lookupExtensionOwner<T>(point: ExtensionPoint<T>, key: string): string | undefined {
  return contributionsByKey(contributionsTo(point).get()).get(normalized(point, key))?.installation;
}

export function createPointSubIndex<I, V>(
  extract: (value: I) => { key: string; value: V },
): (entries: Entries<I>) => ReadonlyMap<string, V[]> {
  return derived((entries: Entries<I>) => {
    const index = new Map<string, V[]>();
    for (const entry of entries) {
      const { key, value } = extract(entry.value);
      const bucket = index.get(key);
      if (bucket) {
        bucket.push(value);
      } else {
        index.set(key, [value]);
      }
    }
    return index;
  });
}
