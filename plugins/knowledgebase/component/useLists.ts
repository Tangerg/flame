import {
  contributionTopic,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { distinctIdPrefixes } from "@flame/ui/workspace-labels";
import type { Material, Operations } from "./operations";

/** Everything the project keeps. A change of a material also changes what cites it. */
export const useLists = (
  context: WorkbenchContext,
  operations: Operations,
  project: string,
  locale: string,
) =>
  useRuntimeSnapshot(
    context,
    [contributionTopic(context)],
    (signal) => readLists(operations, project, locale, signal),
    { subject: project, refreshOn: locale },
  );

export type Lists = NonNullable<ReturnType<typeof useLists>["value"]>;
export type ListedMaterial = Lists["materials"][number];

function nameMaterials(materials: Material[]) {
  const codes = new Map<string, string>();
  for (const group of Map.groupBy(materials, ({ title }) => title).values()) {
    if (group.length === 1) continue;
    for (const [id, code] of distinctIdPrefixes(group.map(({ id }) => id))) {
      codes.set(id, code);
    }
  }
  return materials.map((material) => {
    const code = codes.get(material.id);
    return {
      ...material,
      displayTitle: code ? `${material.title} · ${code}` : material.title,
    };
  });
}

export async function readLists(
  operations: Operations,
  project: string,
  locale: string,
  signal: AbortSignal,
) {
  const { materials, claims, works, unread } = await operations.ask(
    "review",
    { project },
    signal,
  );
  const { compare } = new Intl.Collator(locale, { numeric: true });
  return {
    materials: nameMaterials(materials).sort((a, b) =>
      compare(a.displayTitle, b.displayTitle),
    ),
    claims: claims.toSorted(({ statement: a = "" }, { statement: b = "" }) =>
      compare(a, b),
    ),
    works: works.toSorted((a, b) => compare(a.title, b.title)),
    unread,
  };
}
