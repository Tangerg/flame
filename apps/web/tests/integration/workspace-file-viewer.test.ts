import { beforeEach, expect, it, onTestFinished, vi } from "vitest";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { createWorkspace } from "@/features/workspace/adapters/workspace";
import { createBrowserHost } from "@/platform/browserHost";
import { WORKSPACE_DOCK_LAUNCHER } from "@/features/workspace/public/navigation";
import { fileView } from "@/features/workspace/views";
import { createMemoryNavigator } from "@/test/memoryNavigator";

beforeEach(async () => {
  vi.stubGlobal("localStorage", sessionStorage);
  onTestFinished(() => {
    sessionStorage.clear();
    vi.unstubAllGlobals();
  });
  const host = await startKernel([fileView]);
  onTestFinished(() => stopKernel(host));
});

function fileWorkspace() {
  const navigator = createMemoryNavigator({ session: "reader" });
  const owner = createWorkspace(navigator, createBrowserHost(), () => false);
  onTestFinished(owner.dispose);
  owner.dock.activate("runtime");
  owner.dock.store.getState().activateSessionScope("reader");
  return { navigator, workspace: owner.access.navigation, dock: owner.dock };
}

it("returns to chat in one close without losing the file available beside it", () => {
  const { workspace } = fileWorkspace();
  workspace.openFile("docs/notes.md");
  const id = workspace.dock().activeViewId;
  if (!id) throw new Error("opening a file did not select its Dock tab");

  workspace.openView(id, { placement: "main" });
  expect(workspace.activeViewId()).toBe(id);
  workspace.closeView(id);
  expect(workspace.activeViewId()).toBeNull();
  expect(workspace.dock()).toMatchObject({ activeViewId: id, reading: false });

  workspace.showDock(WORKSPACE_DOCK_LAUNCHER, "when-narrow", undefined);
  expect(workspace.dock()).toMatchObject({ activeViewId: id, reading: true });
});

it("fills the workspace with the Dock and closes it with its last tab", () => {
  const { workspace } = fileWorkspace();
  workspace.openFile("docs/notes.md");
  const notes = workspace.dock().activeViewId;
  if (!notes) throw new Error("opening a file did not select its Dock tab");
  workspace.pinFileView(notes);

  workspace.fillWithDock(true);
  workspace.openFile("README.md");
  expect(workspace.dock()).toMatchObject({ filling: true, tabs: [{ viewId: notes }, {}] });

  workspace.closeDockView(workspace.dock().activeViewId!);
  expect(workspace.dock()).toMatchObject({ activeViewId: notes, filling: true });
  workspace.closeDockView(notes);
  expect(workspace.dock()).toMatchObject({ open: false, tabs: [] });
  expect(workspace.activeViewId()).toBeNull();
});

it("keeps a pinned file in its tab while plain opens reuse the preview", () => {
  const { navigator, workspace } = fileWorkspace();
  const path = "docs/notes.md";
  const intent = workspace.openFile(path);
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

  expect(workspace.openFile(path)).toBe(intent);
  workspace.pinFileView(tab.viewId);
  workspace.openFile("README.md");
  const preview = workspace.dock().activeViewId;
  expect(preview).not.toBe(tab.viewId);
  workspace.openFile("LICENSE");
  expect(workspace.dock().activeViewId).toBe(preview);
  expect(workspace.dock().tabs).toHaveLength(2);

  workspace.openFile(path);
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
  workspace.openFile(path);
  expect(workspace.dock().tabs).toHaveLength(1);
  expect(workspace.dock().activeViewId).toBe(preview);
});

it("isolates readers and material links across Sessions, reload and Runtime changes", () => {
  const { workspace, dock } = fileWorkspace();
  const state = dock.store.getState();
  const path = "docs/notes.md";
  const intent = workspace.openFile(path);
  const [tab] = workspace.dock().tabs;
  if (!tab) throw new Error("missing file tab");
  workspace.pinFileView(tab.viewId);
  const page = { startLine: 201, endLine: 400 };
  workspace.updateFileViewer(intent, (viewer) => ({ ...viewer, mode: "source", page }));
  const id = "package:delivery:deliverables";
  const original = { target: "document-one@revision-one", source: "flame://task/one" };
  const other = { target: "document-two@revision-two", source: "flame://task/two" };
  state.adoptDockLocation(id, original);
  state.adoptDockLocation("files");
  state.adoptDockLocation(id);

  state.activateSessionScope("second");
  state.adoptDockLocation(id, other);
  const next = workspace.openFile(path, 12);
  workspace.updateFileViewer(next, (viewer) => ({ ...viewer, mode: "rendered" }));
  state.activateSessionScope("reader");
  workspace.updateFileViewer(intent, () => {
    throw new Error("retired reader updated the page");
  });
  expect(workspace.dock().fileReaders.get(tab.viewId)?.viewer).toMatchObject({
    mode: "source",
    page,
  });

  const restored = fileWorkspace();
  const current = restored.dock.store.getState;
  expect(restored.workspace.dock().fileReaders.get(tab.viewId)).toEqual({
    pinned: true,
    viewer: { intent: { path, line: 0 }, mode: "source", scroll: { current: null } },
  });
  expect(current().dockAddresses.get(id)).toEqual(original);
  current().activateSessionScope("second");
  expect([...restored.workspace.dock().fileReaders.values()]).toEqual([
    {
      pinned: false,
      viewer: { intent: { path, line: 12 }, mode: "rendered", scroll: { current: null } },
    },
  ]);
  expect(current().dockAddresses.get(id)).toEqual(other);
  current().closeDockTab(id);
  current().adoptDockLocation(id);
  expect(current().dockAddresses.has(id)).toBe(false);
  restored.dock.activate("different-runtime");
  current().activateSessionScope("reader");
  expect(current().dockAddresses.has(id)).toBe(false);
  expect(restored.workspace.dock().fileReaders.size).toBe(0);
});
