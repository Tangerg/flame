import { tupleKey } from "@/lib/tupleKey";
import type { BindingChoice, Source } from "@flame/runtime-client/wire";

export function sourceKey(source: Readonly<Source>) {
  return tupleKey(
    source.installationId,
    source.release,
    source.contributionId,
    source.contract,
    source.contractDigest,
  );
}

/** Names an author across every release of its installation. */
export function choiceKey(choice: Readonly<BindingChoice>) {
  return tupleKey(choice.installationId, choice.contributionId, choice.contractDigest);
}
