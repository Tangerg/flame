import type { ComponentSource } from "@flame/component-sdk";
import type { ComparisonMode } from "@flame/runtime-client/wire";
import type { FileVersion, ViewedFiles } from "./diffRead";

function createViewedFiles() {
  const sessions = new Map<string, ViewedFiles>();
  const listeners = new Set<() => void>();
  return {
    read(scope: string) {
      return sessions.get(scope);
    },
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    update(
      scope: string,
      mode: ComparisonMode,
      path: string,
      version?: FileVersion,
    ) {
      const previous = sessions.get(scope);
      const files = new Map(previous?.[mode]);
      if (version) {
        files.set(path, version);
      } else {
        files.delete(path);
      }
      const next = { ...previous };
      if (files.size) {
        next[mode] = files;
      } else {
        delete next[mode];
      }
      if (Object.keys(next).length) {
        sessions.set(scope, next);
      } else {
        sessions.delete(scope);
      }
      for (const listener of listeners) {
        listener();
      }
    },
    clear() {
      sessions.clear();
      for (const listener of listeners) {
        listener();
      }
      listeners.clear();
    },
  };
}

export type ViewedFileStore = ReturnType<typeof createViewedFiles>;
const releasesByRuntime = new WeakMap<
  object,
  Map<string, { files: ViewedFileStore; sources: number }>
>();

/**
 * The summary action and reader are admitted separately within the same release.
 */
export function captureViewedFiles({
  component,
  runtimeIdentity,
  signal,
}: ComponentSource) {
  signal.throwIfAborted();
  let releases = releasesByRuntime.get(runtimeIdentity);
  if (!releases) {
    releases = new Map();
    releasesByRuntime.set(runtimeIdentity, releases);
  }
  const key = JSON.stringify([component.installationId, component.release]);
  const release = releases.get(key) ?? {
    files: createViewedFiles(),
    sources: 0,
  };
  releases.set(key, release);
  release.sources += 1;
  signal.addEventListener(
    "abort",
    () => {
      if (--release.sources !== 0) return;
      releases.delete(key);
      release.files.clear();
    },
    { once: true },
  );
  return release.files;
}

export function viewedFilesScope(
  sessionId: string | undefined,
  workspaceId: string,
) {
  return JSON.stringify([sessionId, workspaceId]);
}
