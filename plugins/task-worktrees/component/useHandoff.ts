import { useEffect, useState } from "react";
import {
  failureText,
  type Translate,
  type WorkspaceComponentContext,
} from "@flame/component-sdk";
import { isErrorType } from "@flame/runtime-client";
import type { Handoff } from "@flame/runtime-client/wire";
import { useContentVisible } from "@flame/ui";
import { type HandoffFile, readHandoffFiles } from "./handoffFiles";
import { repositoryName, shortCommit, type Worktree } from "./worktrees";

export interface HandoffReading {
  path?: string;
  layout: "unified" | "split";
  top: number;
}

export interface HandoffPosition {
  digest: string;
  reading: HandoffReading;
}

export interface ReviewedHandoff extends HandoffPosition {
  handoff: Handoff;
  files: HandoffFile[];
}

type State =
  | { phase: "loading"; accepted?: ReviewedHandoff; resume?: HandoffPosition }
  | { phase: "failed"; message: string }
  | { phase: "ready"; accepted: ReviewedHandoff };

export function useHandoff({
  t,
  context: { runtime, signal, track },
  worktree,
  resume,
  remember,
}: {
  t: Translate;
  context: Pick<
    WorkspaceComponentContext<"tasks">,
    "runtime" | "signal" | "track"
  >;
  worktree: Worktree;
  resume?: HandoffPosition;
  remember(position: HandoffPosition | undefined): void;
}) {
  const visible = useContentVisible();
  const [state, setState] = useState<State>({ phase: "loading", resume });
  const loading = state.phase === "loading" ? state : undefined;
  const { id: taskId, version, available } = worktree.task;
  const repository = repositoryName(worktree);
  const commit = shortCommit(worktree);

  useEffect(() => {
    if (!loading || !visible || !available) return;
    const stop = new AbortController();
    const reading = AbortSignal.any([stop.signal, signal]);
    const refuse = (message: string) => {
      if (reading.aborted) return;
      remember(undefined);
      setState({ phase: "failed", message });
    };
    void track(async () => {
      const handoff = await runtime.tasks.previewHandoff(
        { taskId, version },
        reading,
      );
      return {
        handoff,
        patch: await runtime.content.read(handoff.patch, reading),
      };
    }).then(
      ({ handoff, patch }) => {
        if (reading.aborted) return;
        const { digest } = handoff;
        const { resume, accepted } = loading;
        if (resume && resume.digest !== digest) {
          refuse(t("previewStale"));
          return;
        }
        let files;
        try {
          files = readHandoffFiles(
            new TextDecoder("utf-8", { fatal: true }).decode(patch),
          );
        } catch {
          refuse(t("previewUnreadable"));
          return;
        }
        const position: HandoffPosition = {
          digest,
          reading: resume?.reading ?? {
            layout: accepted?.reading.layout ?? "unified",
            top: 0,
          },
        };
        remember(position);
        setState({ phase: "ready", accepted: { handoff, files, ...position } });
      },
      (error: unknown) =>
        refuse(
          isErrorType(error, "workspace_changed")
            ? t("destinationMoved", { repository, commit })
            : failureText(error, t("failed")),
        ),
    );
    return () => stop.abort();
  }, [
    loading,
    visible,
    available,
    taskId,
    version,
    repository,
    commit,
    remember,
    runtime,
    signal,
    t,
    track,
  ]);

  const accepted = "accepted" in state ? state.accepted : undefined;
  return {
    phase: state.phase,
    problem: state.phase === "failed" ? state.message : undefined,
    accepted,
    refresh: () => setState({ phase: "loading", accepted }),
    // Opening a file settles on the preview it belongs to, over a refresh.
    read(reading: HandoffReading) {
      if (signal.aborted || !accepted) return;
      remember({ digest: accepted.digest, reading });
      const shown = accepted.reading;
      if (reading.path !== shown.path || reading.layout !== shown.layout)
        setState({ phase: "ready", accepted: { ...accepted, reading } });
    },
  };
}
