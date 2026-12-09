import { expect, it } from "vitest";
import {
  retainOpenViewTitles,
  workspaceFileViewTitles,
} from "@/features/shell/workbench/panel/useWorkspaceViewTitles";
import {
  describeWorkspaceViews,
  type WorkspaceViewTitle,
  workspaceViewTitle,
} from "@/features/workspace/public/views";
import { labelText } from "@/lib/i18n/index";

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

it("qualifies same-name file tabs with the shortest distinguishing directory suffix", () => {
  const alpha = "long-shared-prefix/alpha-review-scope/alpha/docs/README.md";
  const beta = "long-shared-prefix/beta-review-scope/beta/docs/README.md";
  const root = "README.md";
  const unique = "long-shared-prefix/alpha-review-scope/tips.md";
  const titles = workspaceFileViewTitles([alpha, beta, root, unique]);
  const describe = describeWorkspaceViews(titles.values(), (view) => labelText(view.title));

  expect(describe(titles.get(alpha)!)).toEqual({
    label: "README.md · alpha/docs", unqualified: "README.md", qualifier: "alpha/docs",
  });
  expect(describe(titles.get(beta)!).label).toBe("README.md · beta/docs");
  expect(describe(titles.get(root)!).label).toBe("README.md · .");
  expect(describe(titles.get(unique)!)).toEqual({ label: "tips.md" });
});
