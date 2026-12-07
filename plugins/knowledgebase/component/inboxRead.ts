import { useEffect, useState } from "react";
import {
  failureText,
  watchRuntimeTopics,
  type ComponentContext,
} from "@flame/component-sdk";
import type { RuntimeSubscribeRequest } from "@flame/runtime-client/wire";

type Topics = RuntimeSubscribeRequest["topics"];
export const runTopics: Topics = ["runs.changed", "sessions.changed", "interrupts.changed"];
export const projectTopics: Topics = ["projects.changed"];
export const researchTopics: Topics = [
  "plugins.dataChanged",
  "projects.changed",
];
export const projectRunTopics: Topics = ["runs.changed", "projects.changed"];

export function useInboxRead<T>(
  context: ComponentContext,
  topics: Topics,
  read: (signal: AbortSignal) => PromiseLike<T>,
) {
  const [snapshot, setSnapshot] = useState<{ value?: T; error?: string }>({});
  useEffect(() => {
    const observer = new AbortController();
    const signal = AbortSignal.any([observer.signal, context.signal]);
    let active: AbortController | undefined;
    function refresh() {
      active?.abort();
      active = new AbortController();
      const request = AbortSignal.any([signal, active.signal]);
      setSnapshot({});
      void context
        .track(async () => read(request))
        .then(
          (value) => {
            if (!request.aborted) setSnapshot({ value });
          },
          (cause) => {
            if (!request.aborted) setSnapshot({ error: failureText(cause) });
          },
        );
    }
    void context
      .track(() =>
        watchRuntimeTopics(context.runtime, { topics }, signal, refresh),
      )
      .catch((cause) => {
        active?.abort();
        if (!signal.aborted) setSnapshot({ error: failureText(cause) });
      });
    return () => observer.abort();
  }, [context, topics, read]);
  return snapshot;
}
