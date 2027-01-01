import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  type WorkspaceComponentContext,
  observeRuntimeSnapshot,
  snapshotWithdrawn,
} from "@flame/component-sdk";
import type { Comparison, ComparisonMode } from "@flame/runtime-client/wire";
import { parseVisualDiff, readVisualDiff, type VisualDiff } from "./visualDiff";

export interface Read {
  loading: boolean;
  accepted?: VisualDiff;
  /** Why the latest read failed. It stays until a read succeeds. */
  error?: { cause: unknown; mode: ComparisonMode };
}

export type FileVersion = { comparison: Comparison; patch: string };
export type ViewedFiles = Partial<
  Record<ComparisonMode, ReadonlyMap<string, FileVersion>>
>;

function matchesFileVersion(
  accepted: VisualDiff,
  path: string,
  version: FileVersion,
): boolean {
  const current = accepted.comparison;
  const saved = version.comparison;
  const sameBaseline =
    current.workspaceId === saved.workspaceId &&
    current.repositoryId === saved.repositoryId &&
    current.mode === saved.mode &&
    current.before === saved.before &&
    (current.baseCommit ?? current.head) === (saved.baseCommit ?? saved.head);
  return sameBaseline && accepted.patches.get(path)?.source === version.patch;
}

/** The files that still read as they did when the reader marked them. */
export function viewedPaths(
  accepted: VisualDiff,
  marks: ReadonlyMap<string, FileVersion> | undefined,
): ReadonlySet<string> {
  return new Set(
    [...(marks ?? [])].flatMap(([path, version]) =>
      matchesFileVersion(accepted, path, version) ? [path] : [],
    ),
  );
}

/** Paths are addressed relative to the workspace root the diff reads. */
export function diffWorkspace(
  captured: WorkspaceComponentContext<"changes">["workspace"],
) {
  if (!captured?.workspaceId || !captured.focus) {
    throw new Error("Workspace diff requires a workspace context");
  }
  const prefix = captured.hostPath.endsWith("/")
    ? captured.hostPath
    : `${captured.hostPath}/`;
  const path = captured.focus.path;
  return {
    workspaceId: captured.workspaceId,
    hostPath: captured.hostPath,
    focusPath: path.startsWith(prefix) ? path.slice(prefix.length) : path,
    focusRevision: captured.focus.revision,
  };
}

/**
 * One read at a time: a new comparison or refresh aborts the read it supersedes, and
 * a failed refresh keeps the last authorized diff.
 */
export function useDiffRead({
  runtime,
  signal: componentSignal,
  track,
  workspaceId,
  mode,
  visible,
  kept,
}: {
  runtime: WorkspaceComponentContext<"changes">["runtime"];
  signal: AbortSignal;
  track: WorkspaceComponentContext<"changes">["track"];
  workspaceId: string;
  mode: ComparisonMode;
  visible: boolean;
  /** The last comparison of each workspace, shown until the first read is done. */
  kept: Map<string, VisualDiff>;
}) {
  const [read, setRead] = useState<Read>(() => {
    const last = kept.get(workspaceId);
    return {
      loading: true,
      accepted: last?.comparison.mode === mode ? last : undefined,
    };
  });
  const [observationFailed, setObservationFailed] = useState(false);
  const reading = useRef<AbortController>(undefined);
  const accepted = useRef(read.accepted);
  useLayoutEffect(() => {
    accepted.current = read.accepted;
  });
  const failed = useCallback(
    (cause: unknown) => {
      const error = { cause, mode };
      if (snapshotWithdrawn(cause)) {
        reading.current?.abort();
        kept.delete(workspaceId);
        setRead({ loading: false, error });
      } else {
        setRead((previous) => ({ ...previous, loading: false, error }));
      }
    },
    [kept, workspaceId, mode],
  );
  const refresh = useCallback(async () => {
    reading.current?.abort();
    const controller = new AbortController();
    reading.current = controller;
    const signal = AbortSignal.any([componentSignal, controller.signal]);
    setRead((previous) => ({ ...previous, loading: true }));
    try {
      const diff = await track(() =>
        readVisualDiff(runtime, workspaceId, mode, signal),
      );
      if (signal.aborted) return false;
      const next = parseVisualDiff(diff, accepted.current);
      kept.set(workspaceId, next);
      setRead({ loading: false, accepted: next });
      return true;
    } catch (cause) {
      if (!signal.aborted) failed(cause);
      return false;
    }
  }, [runtime, componentSignal, track, mode, workspaceId, kept, failed]);
  useEffect(() => {
    if (!visible) return;
    setObservationFailed(false);
    const stop = observeRuntimeSnapshot(
      { runtime, track, signal: componentSignal },
      { topics: [{ name: "workspace", workspaceId, watchId: "diff" }] },
      () => void refresh(),
      (error) => {
        if (snapshotWithdrawn(error)) failed(error);
        else setObservationFailed(true);
      },
    );
    // The Runtime reports its own edits and Git's. What another application
    // saved is read when the reader comes back.
    const returned = () => {
      if (document.visibilityState === "visible") void refresh();
    };
    window.addEventListener("focus", returned);
    document.addEventListener("visibilitychange", returned);
    return () => {
      stop();
      window.removeEventListener("focus", returned);
      document.removeEventListener("visibilitychange", returned);
      reading.current?.abort();
    };
  }, [componentSignal, runtime, track, visible, workspaceId, refresh, failed]);
  return { read, refresh, observationFailed };
}
