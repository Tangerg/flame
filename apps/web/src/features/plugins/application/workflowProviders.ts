import { tupleKey } from "@/lib/tupleKey";

import type { Source, Role } from "@flame/runtime-client/wire";
export type WorkflowAuthor = Readonly<Source>;
type WorkflowRole = Pick<Role, "role" | "candidates" | "selected">;

export { GOAL_WORKFLOW } from "@flame/runtime-client/wire";

export function sourceKey(source: WorkflowAuthor) {
  return tupleKey(
    source.installationId,
    source.release,
    source.contributionId,
    source.contract,
    source.contractDigest,
  );
}

export class WorkflowProviders {
  #roles = new Map<string, Set<string>>();
  #selections = new Map<string, string>();
  #listeners = new Set<() => void>();

  readonly subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => {
      this.#listeners.delete(listener);
    };
  };

  selected(role: string) {
    return this.#selections.get(role);
  }

  admits(role: string, source: WorkflowAuthor | undefined) {
    return source !== undefined && this.#roles.get(role)?.has(sourceKey(source)) === true;
  }

  publish(choices: readonly WorkflowRole[]) {
    const roles = new Map<string, Set<string>>();
    const selected = new Map<string, string>();
    for (const choice of choices) {
      const candidates = new Set(choice.candidates.map(sourceKey));
      roles.set(choice.role, candidates);
      if (choice.selected) {
        const key = sourceKey(choice.selected);
        if (candidates.has(key)) selected.set(choice.role, key);
      }
    }
    this.#roles = roles;
    this.#selections = selected;
    for (const listener of this.#listeners) listener();
  }
}
