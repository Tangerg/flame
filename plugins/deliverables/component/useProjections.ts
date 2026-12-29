import { useCallback, useMemo } from "react";
import { useContextState, type WorkbenchContext } from "@flame/component-sdk";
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

export function useProjections(
  context: WorkbenchContext,
  operations: DeliverableOperations,
  signal: AbortSignal,
) {
  const requests = useMemo(
    () => new Map<ViewMethod, AbortController>(),
    [context],
  );
  const [projections, setProjections] = useContextState<Projections>(context);

  const query = useCallback(
    async <K extends ViewMethod>(
      method: K,
      input: MethodInputs[K],
    ): Promise<MethodOutputs[K] | undefined> => {
      if (signal.aborted) return;
      requests.get(method)?.abort();
      const request = new AbortController();
      requests.set(method, request);
      const lifetime = AbortSignal.any([signal, request.signal]);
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
      let partial: MethodOutputs[K] | undefined;
      try {
        let value = await operations.query(method, input, lifetime);
        // Annotations keep the order in which they were added. Read the whole
        // chain before replacing a visible list.
        if (PER_DOCUMENT.has(method)) {
          while ("next" in value && value.next) {
            lifetime.throwIfAborted();
            partial = value;
            const page: MethodOutputs[K] = await operations.query(
              method,
              { ...input, before: value.next },
              lifetime,
            );
            if (Array.isArray(page) || !("entries" in page)) {
              throw new Error("deliverables: expected an annotation page");
            }
            value = { ...page, entries: [...value.entries, ...page.entries] };
          }
        }
        if (lifetime.aborted) return;
        setProjections((previous) => ({
          ...previous,
          [method]: { input, value, loading: false },
        }));
        return value;
      } catch (error) {
        if (!lifetime.aborted) {
          setProjections((previous) => {
            const existing = previous ?? {};
            return {
              ...existing,
              [method]: {
                ...existing[method],
                input: existing[method]?.input ?? input,
                value: existing[method]?.value ?? partial,
                loading: false,
                error,
              },
            };
          });
        }
      }
    },
    [operations, requests, setProjections, signal],
  );
  const abort = useCallback(
    (method: ViewMethod) => requests.get(method)?.abort(),
    [requests],
  );

  return { values: projections ?? {}, query, abort };
}
