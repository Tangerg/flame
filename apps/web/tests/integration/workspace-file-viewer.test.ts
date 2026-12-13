import { expect, it, onTestFinished, vi } from "vitest";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { createContextDockStore } from "@/features/workspace/adapters/contextDockStore";
import { createWorkspaceNavigation } from "@/features/workspace/adapters/navigationStatePort";
import { createShellLayoutStore } from "@/features/workspace/adapters/shellLayoutStore";
import { WORKSPACE_DOCK_CATALOG } from "@/features/workspace/public/navigation";
import { fileView } from "@/features/workspace/views";
import { createMemoryNavigator } from "@/test/memoryNavigator";

async function fileWorkspace() {
  const host = await startKernel([fileView]);
  onTestFinished(() => stopKernel(host));
  const dock = createContextDockStore();
  dock.store.getState().activateSessionScope("reader");
  const navigator = createMemoryNavigator({ session: "reader" });
  const workspace = createWorkspaceNavigation(
    navigator,
    dock,
    createShellLayoutStore(),
    () => {
      throw new Error("opening a file does not create a workspace reference");
    },
  );
  onTestFinished(workspace.dispose);
  return { navigator, workspace };
}

it("returns to chat in one close without losing the file available beside it", async () => {
  const { workspace } = await fileWorkspace();
  workspace.openFile("docs/notes.md", undefined);
  const id = workspace.dock().activeViewId;
  if (!id) throw new Error("opening a file did not select its Dock tab");

  workspace.openView(id, { placement: "main" });
  expect(workspace.activeViewId()).toBe(id);
  workspace.closeView(id);
  expect(workspace.activeViewId()).toBeNull();
  expect(workspace.dock()).toMatchObject({ activeViewId: id, reading: false });

  workspace.showDock(WORKSPACE_DOCK_CATALOG, "when-narrow", undefined);
  expect(workspace.dock()).toMatchObject({ activeViewId: id, reading: true });
});

it("keeps a pinned file in its tab while plain opens reuse the preview", async () => {
  const { navigator, workspace } = await fileWorkspace();
  const path = "docs/notes.md";
  const intent = workspace.openFile(path, undefined);
  const [tab] = workspace.dock().tabs;
  if (!tab) throw new Error("opening from the workspace did not create a Dock tab");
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

  expect(workspace.openFile(path, undefined)).toBe(intent);
  workspace.pinFileView(tab.viewId);
  workspace.openFile("README.md", undefined);
  const preview = workspace.dock().activeViewId;
  expect(preview).not.toBe(tab.viewId);
  workspace.openFile("LICENSE", undefined);
  expect(workspace.dock().activeViewId).toBe(preview);
  expect(workspace.dock().tabs).toHaveLength(2);

  workspace.openFile(path, undefined);
  expect(workspace.dock().tabs[0]).toBe(tab);
  expect(workspace.dock().activeViewId).toBe(tab.viewId);
  expect(workspace.dock().fileReaders.get(tab.viewId)?.viewer).toMatchObject({
    mode: "source",
    page,
    scroll: { current: position },
  });

  workspace.openFile(path, 35);
  expect(workspace.dock().fileReaders.get(tab.viewId)?.viewer).toEqual({
    intent: { path, line: 35, expectedSha256: undefined },
    scroll: { current: null },
  });
  workspace.closeDockView(tab.viewId);
  navigator.back();
  expect(workspace.dock().activeViewId).toBe(preview);
  expect(workspace.dock().fileReaders.has(tab.viewId)).toBe(false);
  workspace.openFile(path, undefined);
  expect(workspace.dock().tabs).toHaveLength(1);
  expect(workspace.dock().activeViewId).toBe(preview);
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
  const original = dock.store.getState().fileReaders.get("file")?.viewer;
  if (!original) throw new Error("the legacy file intent did not restore");
  expect(original.intent).toEqual(address);
  expect(original.mode).toBeUndefined();

  const page = { startLine: 201, endLine: 400 };
  dock.store
    .getState()
    .updateFileViewer(original.intent, (viewer) => ({ ...viewer, mode: "source", page }));
  const inSource = dock.store.getState().fileReaders.get("file")?.viewer;
  expect(inSource?.intent).toBe(original.intent);
  expect(inSource?.mode).toBe("source");
  expect(inSource?.page).toBe(page);
  dock.store.getState().setFileViewer("file", original);
  expect(dock.store.getState().fileReaders.get("file")?.viewer).toBe(inSource);
  dock.store.getState().pinFileView("file");

  dock.store.getState().activateSessionScope("second");
  const secondIntent = { ...address };
  dock.store.getState().setFileViewer("file", { intent: secondIntent, scroll: { current: null } });
  const jumped = { ...secondIntent, line: 12 };
  dock.store.getState().updateFileViewer(secondIntent, () => ({
    intent: jumped,
    scroll: { current: null },
  }));
  dock.store.getState().updateFileViewer(jumped, (viewer) => ({ ...viewer, mode: "rendered" }));
  dock.store.getState().activateSessionScope("first");
  const firstAgain = dock.store.getState().fileReaders.get("file")?.viewer;
  expect(firstAgain?.mode).toBe("source");
  expect(firstAgain?.page).toEqual(page);
  expect(firstAgain?.intent).not.toBe(original.intent);

  const reloaded = createContextDockStore();
  reloaded.activate("runtime");
  reloaded.store.getState().activateSessionScope("second");
  expect(reloaded.store.getState().fileReaders.get("file")?.viewer).toEqual({
    intent: jumped,
    mode: "rendered",
    scroll: { current: null },
  });
  reloaded.store.getState().activateSessionScope("first");
  const reader = reloaded.store.getState().fileReaders.get("file");
  expect(reader?.pinned).toBe(true);
  const restored = reader?.viewer;
  if (!restored) throw new Error("the first Session did not restore its file");
  expect(restored).toEqual({ intent: address, mode: "source", scroll: { current: null } });

  const reopened = { ...address };
  reloaded.store.getState().setFileViewer("file", { intent: reopened, scroll: { current: null } });
  reloaded.store
    .getState()
    .updateFileViewer(restored.intent, (viewer) => ({ ...viewer, mode: "source", page }));
  const fresh = reloaded.store.getState().fileReaders.get("file")?.viewer;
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
