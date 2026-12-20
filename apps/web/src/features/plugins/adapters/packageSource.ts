import type { CatalogEntry, PackageSource } from "@flame/runtime-client/wire";
import type { PackageOperations } from "./packages";

export type PackageChoice = File | CatalogEntry;

export async function preparePackageSource(
  operations: PackageOperations,
  choice: PackageChoice,
): Promise<PackageSource> {
  if (!(choice instanceof File)) {
    const { catalogId, entryId, sha256 } = choice;
    return { kind: "catalog", catalogId, entryId, sha256 };
  }
  return operations.track(async (signal) => {
    signal.throwIfAborted();
    const data = new Uint8Array(await choice.arrayBuffer());
    signal.throwIfAborted();
    const { value } = await operations.content.stage(
      {
        key: crypto.randomUUID(),
        purpose: "package",
        name: choice.name,
        mediaType: "application/zip",
        data,
      },
      signal,
    );
    return { kind: "upload" as const, ref: value.ref, sha256: value.sha256 };
  });
}
