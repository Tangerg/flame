import { tupleKey } from "@/lib/tupleKey";
import type { Source } from "@flame/runtime-client/wire";

export function sourceKey(source: Readonly<Source>) {
  return tupleKey(
    source.installationId,
    source.release,
    source.contributionId,
    source.contract,
    source.contractDigest,
  );
}
