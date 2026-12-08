import { expect, it, onTestFinished, vi } from "vitest";
import { createContextDockStore } from "@/features/workspace/adapters/contextDockStore";
import { createWorkspaceNavigation } from "@/features/workspace/adapters/navigationStatePort";
import { createShellLayoutStore } from "@/features/workspace/adapters/shellLayoutStore";
import { createMemoryNavigator } from "@/test/memoryNavigator";

it("resumes a retained file on a plain open and honors an explicit line", () => {
  const dock = createContextDockStore();
  dock.store.getState().activateSessionScope("reader");
  const workspace = createWorkspaceNavigation(
    createMemoryNavigator({ session: "reader" }),
    dock,
    createShellLayoutStore(),
    () => {
      throw new Error("opening a file does not create a workspace reference");
    },
  );
  onTestFinished(workspace.dispose);
  const path = "docs/notes.md";
  const intent = workspace.openFile(path, undefined);
  const page = { startLine: 201, endLine: 400 };
  const position = {
    ...page,
    mode: "source" as const,
    version: { path, sha256: "a".repeat(64) },
    top: 972,
  };
  workspace.updateFileViewer(
    intent,
    (viewer) => ({
      ...viewer,
      mode: "source",
      page,
      scroll: { current: position },
    }),
    undefined,
  );

  workspace.openFile(path, undefined);
  expect(dock.store.getState().fileViewer).toMatchObject({
    mode: "source",
    page,
    scroll: { current: position },
  });

  workspace.openFile(path, 35);
  expect(dock.store.getState().fileViewer).toEqual({
    intent: { path, line: 35, expectedSha256: undefined },
    scroll: { current: null },
  });
});

it("restores each Session's file viewer and ignores updates for a replaced intent", () => {
  const address = { path: "docs/notes.md", line: 0 };
  const storage = new Map<string, string>([
    [
      "flame.context-dock.by-runtime-store:runtime",
      JSON.stringify({
        version: 1,
        state: {
          sessionScopes: [
            [
              "first",
              {
                dockViewIds: ["file"],
                lastViewId: "file",
                fileFocus: { path: "", revision: "0" },
                fileViewer: address,
                memory: { expandedDirs: ["docs"], lastFilePath: address.path },
              },
            ],
          ],
        },
      }),
    ],
  ]);
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => storage.get(key) ?? null,
    setItem: (key: string, value: string) => storage.set(key, value),
    removeItem: (key: string) => storage.delete(key),
  });
  onTestFinished(() => {
    vi.unstubAllGlobals();
  });

  const dock = createContextDockStore();
  dock.activate("runtime");
  dock.store.getState().activateSessionScope("first");
  const original = dock.store.getState().fileViewer;
  if (!original) throw new Error("the legacy file intent did not restore");
  expect(original.intent).toEqual(address);
  expect(original.mode).toBeUndefined();

  const page = { startLine: 201, endLine: 400 };
  dock.store
    .getState()
    .updateFileViewer(original.intent, (viewer) => ({ ...viewer, mode: "source", page }));
  const inSource = dock.store.getState().fileViewer;
  expect(inSource?.intent).toBe(original.intent);
  expect(inSource?.mode).toBe("source");
  expect(inSource?.page).toBe(page);
  dock.store.getState().setFileViewer(original);
  expect(dock.store.getState().fileViewer).toBe(inSource);

  dock.store.getState().activateSessionScope("second");
  const secondIntent = { ...address };
  dock.store.getState().setFileViewer({ intent: secondIntent, scroll: { current: null } });
  const jumped = { ...secondIntent, line: 12 };
  dock.store.getState().updateFileViewer(secondIntent, () => ({
    intent: jumped,
    scroll: { current: null },
  }));
  dock.store.getState().updateFileViewer(jumped, (viewer) => ({ ...viewer, mode: "rendered" }));
  dock.store.getState().activateSessionScope("first");
  const firstAgain = dock.store.getState().fileViewer;
  expect(firstAgain?.mode).toBe("source");
  expect(firstAgain?.page).toEqual(page);
  expect(firstAgain?.intent).not.toBe(original.intent);

  const reloaded = createContextDockStore();
  reloaded.activate("runtime");
  reloaded.store.getState().activateSessionScope("second");
  expect(reloaded.store.getState().fileViewer).toEqual({
    intent: jumped,
    mode: "rendered",
    scroll: { current: null },
  });
  reloaded.store.getState().activateSessionScope("first");
  const restored = reloaded.store.getState().fileViewer;
  if (!restored) throw new Error("the first Session did not restore its file");
  expect(restored).toEqual({ intent: address, mode: "source", scroll: { current: null } });

  const reopened = { ...address };
  reloaded.store.getState().setFileViewer({ intent: reopened, scroll: { current: null } });
  reloaded.store
    .getState()
    .updateFileViewer(restored.intent, (viewer) => ({ ...viewer, mode: "source", page }));
  const fresh = reloaded.store.getState().fileViewer;
  expect(fresh?.intent).toBe(reopened);
  expect(fresh?.mode).toBeUndefined();
  expect(fresh?.page).toBeUndefined();
});

it("keeps a tab's material address within its original Session through reload", () => {
  const storage = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => storage.get(key) ?? null,
    setItem: (key: string, value: string) => storage.set(key, value),
    removeItem: (key: string) => storage.delete(key),
  });
  onTestFinished(() => {
    vi.unstubAllGlobals();
  });

  const id = "package:delivery:deliverables";
  const original = { target: "document-one@revision-one", source: "flame://task/one" };
  const other = { target: "document-two@revision-two", source: "flame://task/two" };
  const dock = createContextDockStore();
  dock.activate("runtime");
  dock.store.getState().activateSessionScope("first");
  dock.store.getState().adoptDockLocation(id, original);
  const tab = dock.store.getState().dockTabs[0];
  dock.store.getState().adoptDockLocation("files");
  dock.store.getState().adoptDockLocation(id);
  expect(dock.store.getState().dockTabs[0]).toBe(tab);

  dock.store.getState().activateSessionScope("second");
  dock.store.getState().adoptDockLocation(id, other);

  const restored = createContextDockStore();
  restored.activate("runtime");
  restored.store.getState().activateSessionScope("first");
  expect(restored.store.getState().dockAddresses.get(id)).toEqual(original);
  restored.store.getState().activateSessionScope("second");
  expect(restored.store.getState().dockAddresses.get(id)).toEqual(other);

  restored.store.getState().closeDockTab(id);
  restored.store.getState().adoptDockLocation(id);
  expect(restored.store.getState().dockAddresses.has(id)).toBe(false);
  restored.activate("different-runtime");
  restored.store.getState().activateSessionScope("first");
  expect(restored.store.getState().dockAddresses.has(id)).toBe(false);
});
