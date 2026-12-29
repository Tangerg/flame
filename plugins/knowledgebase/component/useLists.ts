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
  const [materials, claims, receipts] = await Promise.all([
    operations.ask("materials", { project }, signal),
    operations.ask("claims", { project }, signal),
    operations.ask("works", { project }, signal),
  ]);
  const works = await Promise.allSettled(
    receipts.map(({ id, revision }) =>
      operations.ask("work", { project, id, revision }, signal),
    ),
  );
  const { compare } = new Intl.Collator(locale, { numeric: true });
  return {
    materials: nameMaterials(materials).sort((a, b) =>
      compare(a.displayTitle, b.displayTitle),
    ),
    claims: claims.toSorted(({ statement: a = "" }, { statement: b = "" }) =>
      compare(a, b),
    ),
    works: works
      .flatMap((work) => (work.status === "fulfilled" ? work.value : []))
      .toSorted((a, b) => compare(a.title, b.title)),
    /** Why the other deliverables could not be read. */
    unread: works.flatMap((work): unknown[] =>
      work.status === "rejected" ? [work.reason] : [],
    ),
  };
}
