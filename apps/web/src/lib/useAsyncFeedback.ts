import { useLayoutEffect, useRef, useState } from "react";
import { useT } from "./i18n/index";
import { failureText } from "./rpcErrors";

export type AsyncFeedback =
  { state: "idle" | "busy" } | { state: "ok" } | { state: "error"; reason: string };

export function useAsyncFeedback(materialGeneration?: unknown) {
  const t = useT();
  const generation = useRef(materialGeneration);
  const lease = useRef<object>({});
  const [material, setMaterial] = useState<{ generation: unknown; feedback: AsyncFeedback }>(
    () => ({
      generation: materialGeneration,
      feedback: { state: "idle" },
    }),
  );
  useLayoutEffect(() => {
    if (Object.is(generation.current, materialGeneration)) return;
    generation.current = materialGeneration;
    lease.current = {};
  }, [materialGeneration]);
  const feedback = Object.is(material.generation, materialGeneration)
    ? material.feedback
    : ({ state: "idle" } satisfies AsyncFeedback);

  const publish = (next: AsyncFeedback) => {
    setMaterial({ generation: generation.current, feedback: next });
  };

  const reset = () => {
    lease.current = {};
    publish({ state: "idle" });
  };

  const fail = (reason: string) => publish({ state: "error", reason });

  const run = async (
    op: () => Promise<{ ok: boolean; error?: string }>,
    fallback: string,
    ignoreError?: (error: unknown) => boolean,
  ) => {
    const admittedLease = {};
    lease.current = admittedLease;
    const admittedGeneration = generation.current;
    publish({ state: "busy" });
    const settled = await Promise.try(op).then(
      ({ ok, error }): AsyncFeedback =>
        ok ? { state: "ok" } : { state: "error", reason: error ?? fallback },
      (error: unknown): AsyncFeedback =>
        ignoreError?.(error)
          ? { state: "idle" }
          : { state: "error", reason: failureText(t, error, fallback) },
    );
    if (lease.current === admittedLease && Object.is(generation.current, admittedGeneration)) {
      publish(settled);
    }
  };

  return { feedback, reset, fail, run };
}
