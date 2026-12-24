import { useMemo } from "react";
import type { ComponentScope, PluginClientComponent, ReleaseID } from "@flame/runtime-client/wire";
import { useLocale, type Label, labelText } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { type ComponentType, type ReactNode } from "react";
import { defineExtensionPoint } from "@/extensions/contracts";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { type IconName } from "@/ui/icons/index";
export interface WorkspaceFileRendererProps {
  source: import("@flame/component-sdk").CapturedFile["source"];
  cwd?: string;
  path: string;
  content: string;
  startLine: number;
  totalLines: number;
  truncated?: boolean;
  fallback: ReactNode;
}

export interface WorkspaceFileRendererSpec {
  id: string;
  title: Label;
  localizedTitles?: Readonly<Record<string, string>>;
  extension: string;
  component: ComponentType<WorkspaceFileRendererProps>;
}

export interface WorkspaceViewSpec {
  release?: ReleaseID;
  material?: string;
  id: string;
  title: Label;
  localizedTitles?: Readonly<Record<string, string>>;
  sourceTitle?: string;
  badge?: ComponentType;
  order?: number;
  dock?: {
    defaultPlacement: "dock" | "main";
    icon?: IconName;
    /** How the Dock offers the view, in the views' order. Others open from elsewhere. */
    offer?: "everyday" | "occasional";
    restoreDockOnReturn?: true;
  };
  target?: ComponentScope | "project";
  component: ComponentType;
}

type DockPlacement = NonNullable<WorkspaceViewSpec["dock"]>;
const everyday = { defaultPlacement: "dock", offer: "everyday" } satisfies DockPlacement;
const occasional = { defaultPlacement: "dock", offer: "occasional" } satisfies DockPlacement;
const report = { defaultPlacement: "main", offer: "occasional" } satisfies DockPlacement;

const dockByMaterial = new Map<string, Required<Pick<WorkspaceViewSpec, "order" | "dock">>>([
  ["diff", { order: 40, dock: { ...everyday, icon: "file-diff" } }],
  ["files", { order: 50, dock: { ...everyday, icon: "folder" } }],
  ["terminal", { order: 60, dock: { ...everyday, icon: "terminal" } }],
  ["browser", { order: 70, dock: { ...everyday, icon: "web-window" } }],
  ["document", { order: 90, dock: { ...occasional, icon: "file-output" } }],
  ["worktrees", { order: 100, dock: { ...occasional, icon: "git-branch" } }],
  ["trajectory", { order: 110, dock: { ...occasional, icon: "activity" } }],
  ["computer-control", { order: 120, dock: { ...occasional, icon: "monitor" } }],
  ["usage-live", { order: 130, dock: { ...occasional, icon: "gauge" } }],
  ["usage", { order: 140, dock: { ...report, icon: "chart" } }],
  ["diagnostics", { order: 150, dock: { ...report, icon: "bug" } }],
]);

export function workspaceViewDestination({
  placement,
  scope,
  material,
}: Pick<PluginClientComponent, "placement" | "scope" | "material">): Pick<
  WorkspaceViewSpec,
  "target" | "material" | "order" | "dock"
> {
  if (placement === "projectView") return { target: "project" };
  return { target: scope, material, ...(material ? dockByMaterial.get(material) : undefined) };
}

/** A view of a Session has nothing to show before one starts. */
export function offeredViews(
  views: readonly WorkspaceViewSpec[],
  sessionId: string,
): readonly WorkspaceViewSpec[] {
  return sessionId ? views : views.filter(({ target }) => target !== "session");
}

export function isFileBrowser(view: WorkspaceViewSpec | undefined): boolean {
  return view?.target === "workspace" && view.material === "files";
}

export const WORKSPACE_FILE_RENDERER = defineExtensionPoint<WorkspaceFileRendererSpec>({
  id: "flame.workspace.fileRenderer",
  keying: "single",
});

export const WORKSPACE_VIEW = defineExtensionPoint<WorkspaceViewSpec>({
  id: "flame.workspaceView",
  keying: "single",
});

export type WorkspaceViewTitle = Pick<
  WorkspaceViewSpec,
  "title" | "localizedTitles" | "sourceTitle"
>;

export interface WorkspaceViewDisplayTitle {
  label: string;
  unqualified?: string;
  qualifier?: string;
}

export function workspaceViewTitle(view: WorkspaceViewTitle, locale: string): Label {
  return view.localizedTitles
    ? { text: presentationTitle(labelText(view.title), view.localizedTitles, locale) }
    : view.title;
}

export function describeWorkspaceViews(
  views: Iterable<WorkspaceViewTitle>,
  labelFor: (view: WorkspaceViewTitle) => string,
): (view: WorkspaceViewTitle) => WorkspaceViewDisplayTitle {
  const compare = (label: string) => label.normalize("NFKC").trim().toLowerCase();
  const sourcesByLabel = new Map<string, string[]>();
  for (const view of views) {
    const key = compare(labelFor(view));
    const sources = sourcesByLabel.get(key) ?? [];
    sources.push(view.sourceTitle ?? "Flame");
    sourcesByLabel.set(key, sources);
  }
  return (view) => {
    const label = labelFor(view);
    const sources = sourcesByLabel.get(compare(label));
    if (!sources || sources.length < 2) return { label };
    const source = view.sourceTitle ?? "Flame";
    const displaySource = sources.every((name) => name.startsWith("Flame "))
      ? source.slice("Flame ".length)
      : source;
    return { label: `${label} · ${displaySource}`, unqualified: label, qualifier: displaySource };
  };
}

export type DockOffers = Record<
  NonNullable<DockPlacement["offer"]>,
  { id: string; title: string; icon?: IconName }[]
>;

export function dockOffers(
  views: readonly WorkspaceViewSpec[],
  titleFor: (id: string) => WorkspaceViewDisplayTitle | undefined,
): DockOffers {
  const offered = (offer: DockPlacement["offer"]) =>
    views.flatMap(({ id, dock }) => {
      const title = dock?.offer === offer ? titleFor(id) : undefined;
      return title ? [{ id, title: title.label, icon: dock?.icon }] : [];
    });
  return { everyday: offered("everyday"), occasional: offered("occasional") };
}

export function soleFileBrowser(views: Iterable<WorkspaceViewSpec>): WorkspaceViewSpec | undefined {
  let browser: WorkspaceViewSpec | undefined;
  for (const view of views) {
    if (!isFileBrowser(view)) continue;
    if (browser) return undefined;
    browser = view;
  }
  return browser;
}

export function useWorkspaceViews(): WorkspaceViewSpec[] {
  const entries = useExtensionPoint(WORKSPACE_VIEW);
  const locale = useLocale();
  return useMemo(
    () =>
      entries.map((entry) =>
        entry.localizedTitles ? { ...entry, title: workspaceViewTitle(entry, locale) } : entry,
      ),
    [entries, locale],
  );
}
