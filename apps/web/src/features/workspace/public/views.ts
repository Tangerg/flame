import { useMemo } from "react";
import type { PluginReleaseRef } from "@flame/runtime-client/wire";
import { useLocale, type Label, labelText } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { type ComponentType, type ReactNode } from "react";
import { defineExtensionPoint } from "@/extensions/contracts";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { type IconName } from "@/ui/icons/index";
export interface WorkspaceFileRendererProps {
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

export type ContextDockGroupId = "outputs" | "files" | "activity" | "environment";

export interface WorkspaceViewSpec {
  release?: PluginReleaseRef;
  material?: string;
  id: string;
  title: Label;
  localizedTitles?: Readonly<Record<string, string>>;
  sourceTitle?: string;
  badge?: ComponentType;
  order?: number;
  dock?: {
    defaultPlacement: "dock" | "main";
    minInlineSize?: number;
    group?: ContextDockGroupId;
    icon?: IconName;
    restoreDockOnReturn?: true;
  };
  fileBrowser?: true;
  projectView?: boolean;
  resource?: boolean;
  component: ComponentType;
}

export const WORKSPACE_FILE_RENDERER = defineExtensionPoint<WorkspaceFileRendererSpec>({
  id: "flame.workspace.fileRenderer",
  keying: "single",
});

export const WORKSPACE_VIEW = defineExtensionPoint<WorkspaceViewSpec>({
  id: "flame.workspaceView",
  keying: "single",
});

export type WorkspaceViewTitle = Pick<WorkspaceViewSpec, "title" | "localizedTitles" | "sourceTitle">;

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

export function soleFileBrowser(views: Iterable<WorkspaceViewSpec>): WorkspaceViewSpec | undefined {
  let browser: WorkspaceViewSpec | undefined;
  for (const view of views) {
    if (!view.fileBrowser) continue;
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
