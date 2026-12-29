import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import {
  bindOperations,
  CursorPager,
  keepConnected,
  useContextState,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { useContentVisible } from "@flame/ui";
import { METHODS } from "../contracts/methods";
import {
  CAPABILITY_JSON,
  type MethodChunks,
  type MethodInputs,
  type MethodOutputs,
} from "./methods.generated";
import type { HistoryPage, Snapshot } from "./types";

const HISTORY_PAGE = 20;

function bind(context: WorkbenchContext) {
  if (!context.binding) {
    throw new Error("computer component requires its callable contribution");
  }
  return bindOperations<MethodInputs, MethodOutputs, MethodChunks>(
    context,
    CAPABILITY_JSON,
    { scope: "installation", reference: context.binding.installationId },
  );
}

export type Operations = ReturnType<typeof bind>;

/** What every part of the view reads and speaks with. */
export interface View {
  readonly context: WorkbenchContext;
  readonly operations: Operations;
  readonly locale: string;
  readonly t: Translate;
}

// Every snapshot is complete, so a connection made again has missed nothing. A
// hidden view holds none.
function useControl(context: WorkbenchContext, operations: Operations) {
  const [state, setState] = useContextState<{
    readonly value?: Snapshot;
    readonly loading: boolean;
    /** The connection broke, so the value may no longer hold. */
    readonly lost?: true;
    readonly error?: unknown;
  }>(context);
  const [attempt, setAttempt] = useState(0);
  const visible = useContentVisible();
  useEffect(() => {
    if (!visible) return;
    const watching = new AbortController();
    const signal = AbortSignal.any([context.signal, watching.signal]);
    setState((current) => ({ ...current, loading: true }));
    keepConnected(
      (live) =>
        operations.queryStream(
          METHODS.watch,
          {},
          (value) => {
            if (signal.aborted) return;
            live();
            setState({ value, loading: false });
          },
          signal,
        ),
      signal,
      () => setState((current) => ({ ...current, loading: true, lost: true })),
    ).catch((error: unknown) => {
      if (!signal.aborted) {
        setState((current) => ({
          value: current?.value,
          loading: false,
          error,
        }));
      }
    });
    return () => watching.abort();
  }, [context.signal, operations, visible, attempt, setState]);
  return {
    loading: true,
    ...state,
    reload: () => setAttempt((current) => current + 1),
  };
}

export function useComputer(context: WorkbenchContext) {
  const operations = useMemo(() => bind(context), [context]);
  const control = useControl(context, operations);
  const pager = useMemo(
    () =>
      new CursorPager<HistoryPage>(context.signal, (before, signal) =>
        operations.query(
          METHODS.history,
          { ...(before && { before }), limit: HISTORY_PAGE },
          signal,
        ),
      ),
    [operations, context.signal],
  );
  const history = useSyncExternalStore(pager.subscribe, pager.snapshot);
  useEffect(() => {
    void pager.refresh();
    return pager.stop;
  }, [pager, control.value]);

  return { operations, control, history, pager };
}
