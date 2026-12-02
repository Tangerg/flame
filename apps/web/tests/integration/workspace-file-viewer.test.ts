import { expect, it, onTestFinished, vi } from "vitest";
import { createContextDockStore } from "@/features/workspace/adapters/contextDockStore";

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
  dock.store.getState().setFileViewer({ intent: secondIntent });
  const jumped = { ...secondIntent, line: 12 };
  dock.store.getState().updateFileViewer(secondIntent, () => ({ intent: jumped }));
  dock.store.getState().updateFileViewer(jumped, (viewer) => ({ ...viewer, mode: "rendered" }));
  dock.store.getState().activateSessionScope("first");
  const firstAgain = dock.store.getState().fileViewer;
  expect(firstAgain?.mode).toBe("source");
  expect(firstAgain?.page).toEqual(page);
  expect(firstAgain?.intent).not.toBe(original.intent);

  const reloaded = createContextDockStore();
  reloaded.activate("runtime");
  reloaded.store.getState().activateSessionScope("second");
  expect(reloaded.store.getState().fileViewer).toEqual({ intent: jumped, mode: "rendered" });
  reloaded.store.getState().activateSessionScope("first");
  const restored = reloaded.store.getState().fileViewer;
  if (!restored) throw new Error("the first Session did not restore its file");
  expect(restored).toEqual({ intent: address, mode: "source" });

  const reopened = { ...address };
  reloaded.store.getState().setFileViewer({ intent: reopened });
  reloaded.store
    .getState()
    .updateFileViewer(restored.intent, (viewer) => ({ ...viewer, mode: "source", page }));
  const fresh = reloaded.store.getState().fileViewer;
  expect(fresh?.intent).toBe(reopened);
  expect(fresh?.mode).toBeUndefined();
  expect(fresh?.page).toBeUndefined();
});
