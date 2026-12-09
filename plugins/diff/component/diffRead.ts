import { parseVisualDiff } from "./visualDiff";
import {
  useCallback,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { type ComponentContext } from "@flame/component-sdk";
import type { DiffBaseline, DiffMode } from "@flame/runtime-client/wire";

export type Query = { mode: DiffMode; path?: string };

export type Read = {
  loading: boolean;
  accepted?: ReturnType<typeof parseVisualDiff> & { query: Query; at: string };
  error?: { cause: unknown };
};

export type Selection =
  | { view: "files"; path: string | null }
  | { view: "file"; path: string; returnTo: "files" | "source" };

export type DiffFile = NonNullable<
  Read["accepted"]
>["diff"]["visual"]["manifest"][number];

export type FileVersion = { baseline: DiffBaseline; patch: string };
export type ViewedFiles = Partial<
  Record<DiffMode, ReadonlyMap<string, FileVersion>>
>;
type ReviewState = "pending" | "viewed" | "changed";

export function matchesFileVersion(
  comparison: ReturnType<typeof parseVisualDiff>,
  path: string,
  version: FileVersion,
): boolean {
  const current = comparison.diff.baseline;
  const saved = version.baseline;
  const sameBaseline =
    current.type === "emptyTree" || saved.type === "emptyTree"
      ? current.type === saved.type
      : current.type === saved.type && current.commit === saved.commit;
  return sameBaseline && comparison.rendered.get(path)?.source === version.patch;
}

export function reviewProgress(
  accepted: NonNullable<Read["accepted"]>,
  viewed: ReadonlyMap<string, FileVersion> | undefined,
) {
  const states = new Map<string, ReviewState>();
  let remaining = 0;
  for (const file of accepted.diff.visual.manifest) {
    if (file.binary || !accepted.rendered.has(file.path)) continue;
    const saved = viewed?.get(file.path);
    const state = !saved
      ? "pending"
      : matchesFileVersion(accepted, file.path, saved)
        ? "viewed"
        : "changed";
    states.set(file.path, state);
    if (state !== "viewed") remaining += 1;
  }
  return { states, remaining };
}

export function worktreeReviewProgress(
  read: Read,
  viewed: ReadonlyMap<string, FileVersion> | undefined,
) {
  const accepted = read.accepted;
  if (
    read.loading ||
    read.error ||
    !accepted ||
    accepted.query.mode !== "worktree" ||
    accepted.query.path !== undefined ||
    accepted.diff.visual.truncated
  ) return undefined;
  const { states, remaining } = reviewProgress(accepted, viewed);
  if (states.size > 0) return { total: states.size, remaining };
}

// Paths are addressed relative to the workspace root the diff reads.
export function diffWorkspace(captured: ComponentContext["workspace"]) {
  if (!captured || !captured.focus)
    throw new Error("Workspace diff requires a workspace context");
  const prefix = captured.ref.path.endsWith("/")
    ? captured.ref.path
    : `${captured.ref.path}/`;
  const path = captured.focus.path;
  return {
    ref: captured.ref,
    focusPath: path.startsWith(prefix) ? path.slice(prefix.length) : path,
    focusRevision: captured.focus.revision,
  };
}

// What the accepted read presents for the current selection and query.
export function presentDiff(read: Read, selection: Selection, query: Query) {
  const accepted = read.accepted;
  const files = accepted?.diff.visual.manifest ?? [];
  const selected = files.find((file) => file.path === selection.path);
  const file = selection.view === "file" ? selected : undefined;
  const rendered = file ? accepted?.rendered.get(file.path) : undefined;
  const readable = rendered !== undefined && rendered.file.hunks.length > 0;
  return {
    accepted,
    files,
    hasFiles: files.length > 0,
    truncated: accepted?.diff.visual.truncated === true,
    selected,
    file,
    readableRendering: readable ? rendered : undefined,
    filePatch: file?.binary ? undefined : rendered?.source,
    returnsToFiles: selection.view === "file" && selection.returnTo === "files",
    readingOverview:
      read.loading &&
      query.path === undefined &&
      accepted?.query.path !== undefined,
    scoped: Boolean(query.path || accepted?.query.path),
    refreshFailed: Boolean(read.error && accepted),
  };
}

export function fileNavigation(
  files: DiffFile[],
  filter: string,
  openPath: string | undefined,
  pendingReview?: ReadonlyMap<string, ReviewState>,
) {
  const needle = filter.toLocaleLowerCase();
  const matches = (item: DiffFile) => {
    const state = pendingReview?.get(item.path);
    return (
      (!pendingReview || state === "pending" || state === "changed") &&
      `${item.path} ${item.previousPath ?? ""}`
        .toLocaleLowerCase()
        .includes(needle)
    );
  };
  const matching = files.filter(matches);
  const isOpen = (item: DiffFile) => item.path === openPath;
  // A newly viewed file still anchors navigation between the remaining files.
  const navigationFiles = matching.some(isOpen)
    ? matching
    : pendingReview
      ? files.filter((item) => isOpen(item) || matches(item))
      : files;
  return {
    matching,
    navigationFiles,
    index: navigationFiles.findIndex(isOpen),
  };
}

// One read at a time: a new query or refresh aborts the read it supersedes, and
// a failed read keeps the last accepted diff.
export function useDiffRead({
  runtime,
  signal: componentSignal,
  track,
  workspace,
  query,
  visible,
  onAccepted,
  onFailed,
}: {
  runtime: ComponentContext["runtime"];
  signal: AbortSignal;
  track: ComponentContext["track"];
  workspace: Pick<ReturnType<typeof diffWorkspace>, "ref">;
  query: Query;
  visible: boolean;
  onAccepted?(manifest: DiffFile[]): void;
  onFailed?(): void;
}) {
  const [read, setRead] = useState<Read>({ loading: true });
  const [observationFailed, setObservationFailed] = useState(false);
  const reading = useRef<AbortController>(undefined);
  const callbacks = useRef({ onAccepted, onFailed });
  useLayoutEffect(() => {
    callbacks.current = { onAccepted, onFailed };
  });
  const refresh = useCallback(async () => {
    reading.current?.abort();
    const controller = new AbortController();
    reading.current = controller;
    const signal = AbortSignal.any([componentSignal, controller.signal]);
    setRead((previous) => ({ ...previous, loading: true, error: undefined }));
    try {
      const diff = await track(() =>
        runtime
          .workspace(workspace.ref)
          .diff.get({ ...query, format: "visual" }, signal),
      );
      if (!signal.aborted) {
        const projected = parseVisualDiff(diff);
        const at = new Date().toISOString();
        callbacks.current.onAccepted?.(projected.diff.visual.manifest);
        setRead({ loading: false, accepted: { ...projected, query, at } });
      }
    } catch (error) {
      if (!signal.aborted) {
        callbacks.current.onFailed?.();
        setRead((previous) => ({
          ...previous,
          loading: false,
          error: { cause: error },
        }));
      }
    }
  }, [runtime, componentSignal, track, query, workspace]);
  useEffect(() => {
    void refresh();
    return () => reading.current?.abort();
  }, [refresh]);
  const refreshObserved = useEffectEvent(() => void refresh());
  useEffect(() => {
    if (!visible) return;
    const observer = new AbortController();
    const signal = AbortSignal.any([componentSignal, observer.signal]);
    void track(async () => {
      const { events } = await runtime.runtimeEvents.subscribe(
        { topics: ["files.changed"] },
        signal,
      );
      if (signal.aborted) return;
      setObservationFailed(false);
      refreshObserved();
      for await (const event of events) {
        if (signal.aborted) return;
        if (
          event.type === "resync" ||
          (event.type === "files.changed" && event.workspace?.path === workspace.ref.path)
        ) {
          refreshObserved();
        }
      }
      if (!signal.aborted) setObservationFailed(true);
    }).catch(() => {
      if (!signal.aborted) setObservationFailed(true);
    });
    return () => observer.abort();
  }, [componentSignal, runtime, track, visible, workspace]);
  return { read, refresh, observationFailed };
}
