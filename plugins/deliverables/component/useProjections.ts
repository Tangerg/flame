import { useCallback, useState } from "react";
import {
  SnapshotReads,
  snapshotWithdrawn,
  useContextState,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { stringifyJSON } from "@frame/sdk/json";
import type { MethodInputs, MethodOutputs } from "./methods.generated";
import { METHODS } from "../contracts/methods";
import type { DeliverableOperations } from "./operations";

export type ViewMethod =
  | typeof METHODS.catalog
  | typeof METHODS.read
  | typeof METHODS.threads
  | typeof METHODS.suggestions
  | typeof METHODS.uploads;
type Projection<K extends ViewMethod> = {
  input: MethodInputs[K];
  value?: MethodOutputs[K];
  loading: boolean;
  error?: unknown;
};
type Projections = { [K in ViewMethod]?: Projection<K> };
// Reads of one document's pages keep their value while the same document reads again.
const PER_DOCUMENT = new Set<ViewMethod>([
  METHODS.threads,
  METHODS.suggestions,
]);

type Answer<Value> = { value: Value } | { error: unknown; partial?: Value };

// Annotations keep the order in which they were added. Their whole chain is
// read before it replaces a visible list.
async function readWhole<K extends ViewMethod>(
  operations: DeliverableOperations,
  method: K,
  input: MethodInputs[K],
  signal: AbortSignal,
): Promise<Answer<MethodOutputs[K]>> {
  let partial: MethodOutputs[K] | undefined;
  try {
    let value = await operations.query(method, input, signal);
    while (PER_DOCUMENT.has(method) && "next" in value && value.next) {
      signal.throwIfAborted();
      partial = value;
      const page: MethodOutputs[K] = await operations.query(
        method,
        { ...input, before: value.next },
        signal,
      );
      if (Array.isArray(page) || !("entries" in page)) {
        throw new Error("deliverables: expected an annotation page");
      }
      value = { ...page, entries: [...value.entries, ...page.entries] };
    }
    return { value };
  } catch (error) {
    return { error, partial };
  }
}

export function useProjections(
  context: WorkbenchContext,
  operations: DeliverableOperations,
  signal: AbortSignal,
) {
  const [requests] = useState(() => new SnapshotReads<ViewMethod>());
  const [projections, setProjections] = useContextState<Projections>(context);

  const query = useCallback(
    <K extends ViewMethod>(
      method: K,
      input: MethodInputs[K],
    ): Promise<MethodOutputs[K] | undefined> => {
      return requests.run(
        method,
        [signal],
        (lifetime) => {
          setProjections((previous) => {
            const existing = previous ?? {};
            const prior = existing[method] as Projection<K> | undefined;
            const retain =
              method === METHODS.catalog ||
              method === METHODS.uploads ||
              (PER_DOCUMENT.has(method) &&
                prior &&
                "id" in prior.input &&
                "id" in input &&
                prior.input.id === input.id) ||
              (prior && stringifyJSON(prior.input) === stringifyJSON(input));
            return {
              ...existing,
              [method]: {
                input: retain && prior?.value ? prior.input : input,
                value: retain ? prior?.value : undefined,
                error: retain ? prior?.error : undefined,
                loading: true,
              },
            };
          });
          return readWhole(operations, method, input, lifetime);
        },
        (answer) => {
          if ("value" in answer) {
            const { value } = answer;
            setProjections((previous) => ({
              ...previous,
              [method]: { input, value, loading: false },
            }));
            return value;
          }
          const { error, partial } = answer;
          setProjections((previous) => ({
            ...previous,
            [method]: {
              input: previous?.[method]?.input ?? input,
              value: snapshotWithdrawn(error)
                ? undefined
                : (previous?.[method]?.value ?? partial),
              loading: false,
              error,
            },
          }));
        },
      );
    },
    [operations, requests, setProjections, signal],
  );

  function withdraw() {
    requests.clear();
    setProjections(undefined);
  }

  return { values: projections ?? {}, query, abort: requests.cancel, withdraw };
}
