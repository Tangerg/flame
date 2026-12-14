import { expect, it } from "vitest";
import { workspaceFileViewTitles } from "@/features/shell/workbench/panel/useWorkspaceViewTitles";
import { describeWorkspaceViews } from "@/features/workspace/public/views";
import { labelText } from "@/lib/i18n/index";

it("qualifies same-name file tabs with the shortest distinguishing directory suffix", () => {
  const alpha = "long-shared-prefix/alpha-review-scope/alpha/docs/README.md";
  const beta = "long-shared-prefix/beta-review-scope/beta/docs/README.md";
  const root = "README.md";
  const unique = "long-shared-prefix/alpha-review-scope/tips.md";
  const titles = workspaceFileViewTitles([alpha, beta, root, unique]);
  const describe = describeWorkspaceViews(titles.values(), (view) => labelText(view.title));

  expect(describe(titles.get(alpha)!)).toEqual({
    label: "README.md · alpha/docs",
    unqualified: "README.md",
    qualifier: "alpha/docs",
  });
  expect(describe(titles.get(beta)!).label).toBe("README.md · beta/docs");
  expect(describe(titles.get(root)!).label).toBe("README.md · .");
  expect(describe(titles.get(unique)!)).toEqual({ label: "tips.md" });
});
