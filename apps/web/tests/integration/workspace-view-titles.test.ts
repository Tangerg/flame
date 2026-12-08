import { expect, it } from "vitest";
import { retainOpenViewTitles } from "@/features/shell/workbench/panel/useWorkspaceViewTitles";
import { type WorkspaceViewTitle, workspaceViewTitle } from "@/features/workspace/public/views";

it("retains only the names of known views that stay open when their registration is withdrawn", () => {
  const files = {
    title: { text: "Files" },
    localizedTitles: { zh: "文件" },
    sourceTitle: "File Browser",
    component: () => null,
  };
  const changes = { title: { text: "Changes" } };
  const registered = new Map<string, typeof files | typeof changes>([
    ["files", files],
    ["changes", changes],
  ]);
  const open = new Set(["files", "unknown"]);
  const empty = new Map<string, WorkspaceViewTitle>();
  const remembered = retainOpenViewTitles(empty, registered, open);

  expect([...remembered]).toEqual([
    ["files", {
      title: files.title,
      localizedTitles: files.localizedTitles,
      sourceTitle: files.sourceTitle,
    }],
  ]);

  const withdrawn = retainOpenViewTitles(remembered, empty, open);
  expect(withdrawn).toBe(remembered);
  expect(withdrawn.get("files")?.sourceTitle).toBe("File Browser");
  expect(workspaceViewTitle(withdrawn.get("files")!, "zh")).toEqual({ text: "文件" });
  expect(workspaceViewTitle(withdrawn.get("files")!, "en")).toEqual({ text: "Files" });

  const revised = new Map([["files", { title: { text: "Workspace files" } }]]);
  const returned = retainOpenViewTitles(withdrawn, revised, open);
  expect(returned.get("files")?.title).toEqual({ text: "Workspace files" });
  expect(retainOpenViewTitles(
    returned,
    new Map([["files", { title: { text: "Workspace files" } }]]),
    open,
  )).toBe(returned);
  expect(retainOpenViewTitles(returned, empty, new Set()).size).toBe(0);
});
