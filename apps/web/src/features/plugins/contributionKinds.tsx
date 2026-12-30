import { ASSISTANT_BLOCK_RENDERER } from "@/features/chat/public/assistantBlocks";
import type { PluginClientComponent } from "@flame/runtime-client/wire";

import {
  InstalledMessageAction,
  SelectedMessageAction,
} from "@/features/plugins/ui/InstalledMessageAction";
import { InstalledTranscriptRail } from "@/features/plugins/ui/InstalledTranscriptRail";
import { InstalledTranscriptSearch } from "@/features/plugins/ui/InstalledTranscriptSearch";
import { InstalledCustomThemeEditor } from "@/features/plugins/ui/InstalledCustomThemeEditor";
import { InstalledGoalEditor } from "@/features/plugins/ui/InstalledGoalEditor";
import { SHARED_CLIENT_EFFECT } from "./ui/SharedEffects";
import { tupleKey } from "@/lib/tupleKey";
import { WorkspaceChangesAction } from "./ui/WorkspaceChangesAction";
import { SessionSummaryContribution } from "./ui/SessionSummaryContribution";
import {
  TOOL_RESULT_RENDERER,
  TOOL_STANDING_SURFACE,
  TOOL_VIEW_OPENER,
} from "@/features/chat/public/tools/types";
import type { WorkspaceAccess } from "@/features/workspace/public/workspace";
import { openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { localizedText } from "@flame/component-sdk";
import { activeLocale } from "@/lib/i18n/index";
import type { ThemeAccess } from "@/features/theme/public/theme";
import type { ComponentProps, ComponentType } from "react";
import { ComponentModules } from "@/features/plugins/adapters/componentModules";
import {
  InstalledComponent,
  InstalledComposerStatus,
  RenderingComponent,
  InstalledFileComponent,
  InstalledToolResultComponent,
  InstalledAssistantBlock,
  InstalledSessionActionComponent,
  ComponentBoundary,
  type InstalledComponentProps,
} from "@/features/plugins/ui/InstalledComponent";
import type { FlameClient } from "@flame/runtime-client";
import type { ContributionScope } from "@/extensions/definePlugin";
import {
  WORKSPACE_VIEW,
  WORKSPACE_FILE_RENDERER,
  workspaceViewDestination,
} from "@/features/workspace/public/views";
import { SESSION_ACTION } from "@/features/navigation/public/sessionActions";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
import { settingsGroupForIntent } from "@/features/settings/public/intent";
import { RecordedFileComponent } from "@/features/plugins/ui/RecordedFileComponent";
import { RecordedToolComponent } from "@/features/plugins/ui/RecordedToolComponent";
import { contributePaletteTheme } from "@/features/theme/public/appearance";
import { contributeLayout } from "@/extensions/contributeHelpers";
import {
  type InstalledPackage,
  installedWorkspaceViewTitle,
  releaseID,
  packageScopedId,
} from "@/features/plugins/adapters/packages";

type ComponentEntry = PluginClientComponent;

// One installed component and the scope that owns everything it contributes.
interface PackageComponent {
  lifetime: ContributionScope;
  installation: InstalledPackage;
  entry: ComponentEntry;
  id: string;
  failureScope: string;
  modules: ComponentModules;
  rendering: InstalledComponentProps;
}

export function contributeComponent(target: PackageComponent, workspace: WorkspaceAccess): void {
  switch (target.entry.placement) {
    case "export":
      return;
    case "assistantBlockRenderer":
      return contributeAssistantBlockRenderer(target);
    case "fileRenderer":
      return contributeFileRenderer(target);
    case "toolResultRenderer":
      return contributeToolResultRenderer(target);
    case "sessionAction":
      return contributeSessionAction(target);
    default:
      return contributePlacedComponent(target, workspace);
  }
}

function contributeAssistantBlockRenderer({
  lifetime,
  entry,
  id,
  failureScope,
  modules,
  rendering,
}: PackageComponent) {
  if (entry.selector?.kind !== "markdownFence") {
    throw new Error("Assistant block component requires a Markdown fence selector");
  }
  lifetime.add(
    ASSISTANT_BLOCK_RENDERER,
    {
      id,
      title: { text: entry.title },
      localizedTitles: entry.localizedTitles,
      language: entry.selector.name,
      component: (props) => (
        <ComponentBoundary
          scope={failureScope}
          reload={() => modules.reload()}
          fallback={props.fallback}
        >
          <InstalledAssistantBlock {...rendering} {...props} />
        </ComponentBoundary>
      ),
    },
    { key: id },
  );
}

function contributeFileRenderer({
  lifetime,
  entry,
  id,
  failureScope,
  modules,
  rendering,
}: PackageComponent) {
  if (!entry.selector || entry.selector.kind !== "fileExtension") {
    throw new Error("File component requires an extension selector");
  }
  const File = (
    props: Pick<ComponentProps<typeof InstalledFileComponent>, "file" | "fallback">,
  ) => <InstalledFileComponent {...rendering} {...props} />;
  lifetime.add(
    WORKSPACE_FILE_RENDERER,
    {
      id,
      title: { text: entry.title },
      localizedTitles: entry.localizedTitles,
      extension: entry.selector.name,
      component: (props) => (
        <ComponentBoundary
          scope={failureScope}
          reload={() => modules.reload()}
          fallback={props.fallback}
        >
          <RecordedFileComponent {...props} entry={File} />
        </ComponentBoundary>
      ),
    },
    { key: id },
  );
}

function contributeToolResultRenderer({
  installation,
  lifetime,
  entry,
  id,
  failureScope,
  modules,
  rendering,
}: PackageComponent) {
  if (
    !entry.selector ||
    entry.selector.kind === "fileExtension" ||
    entry.selector.kind === "markdownFence"
  ) {
    throw new Error("Tool result component requires a result selector");
  }
  const Result = (
    props: Pick<ComponentProps<typeof InstalledToolResultComponent>, "toolResult" | "fallback">,
  ) => <InstalledToolResultComponent {...rendering} {...props} />;
  lifetime.add(
    TOOL_RESULT_RENDERER,
    {
      id,
      title: { text: entry.title },
      localizedTitles: entry.localizedTitles,
      inlineResult: entry.inlineResult,
      installationId: installation.id,
      selector: entry.selector,
      component: (props) => (
        <ComponentBoundary
          scope={failureScope}
          reload={() => modules.reload()}
          fallback={props.fallback}
        >
          <RecordedToolComponent {...props} entry={Result} />
        </ComponentBoundary>
      ),
    },
    { key: id },
  );
}

function contributeSessionAction({ lifetime, entry, id, rendering }: PackageComponent) {
  lifetime.add(
    SESSION_ACTION,
    {
      id,
      title: entry.title,
      localizedTitles: entry.localizedTitles,
      component: (props) => <InstalledSessionActionComponent {...rendering} {...props} />,
    },
    { key: id },
  );
}

// Effects and toolbar actions have no surface of their own to show loading or recovery in.
const SURFACELESS_PLACEMENTS = new Set<ComponentEntry["placement"]>([
  "clientEffect",
  "sharedClientEffect",
  "messageAction",
  "workspaceChangesAction",
  "sessionSummary",
  "composerStatus",
  "goalEditor",
  "transcriptRail",
  "transcriptSearch",
  "customThemeEditor",
]);

function placedView(
  installation: InstalledPackage,
  entry: ComponentEntry,
  rendering: InstalledComponentProps,
): ComponentType {
  switch (entry.placement) {
    case "composerStatus":
      return () => <InstalledComposerStatus {...rendering} />;
    case "messageAction": {
      const roles = installation.release.contributions.find(
        (value) => value.id === entry.contributionId,
      )?.roles;
      return roles?.length
        ? () => <SelectedMessageAction {...rendering} roles={roles} />
        : () => <InstalledMessageAction {...rendering} />;
    }
    case "transcriptRail":
      return () => <InstalledTranscriptRail {...rendering} />;
    case "transcriptSearch":
      return () => <InstalledTranscriptSearch {...rendering} />;
    case "customThemeEditor":
      return () => <InstalledCustomThemeEditor {...rendering} />;
    case "goalEditor":
      return () => <InstalledGoalEditor {...rendering} />;
    case "workspaceChangesAction": {
      const targetView = packageScopedId(installation.id, entry.targetView!);
      return () => <WorkspaceChangesAction {...rendering} targetView={targetView} />;
    }
    case "sessionSummary":
      return () => <SessionSummaryContribution {...rendering} />;
    case "clientEffect":
    case "sharedClientEffect":
      return () => <RenderingComponent {...rendering} />;
    default:
      return () => <InstalledComponent {...rendering} scope={entry.scope} />;
  }
}

function contributePlacedComponent(target: PackageComponent, workspace: WorkspaceAccess) {
  const { lifetime, installation, entry, id, failureScope, modules, rendering } = target;
  const { placement } = entry;
  const report = SURFACELESS_PLACEMENTS.has(placement) ? modules.report : undefined;
  const View = placedView(installation, entry, { ...rendering, placement, report });
  const PlacedComponent = () => (
    <ComponentBoundary scope={failureScope} reload={() => modules.reload()} report={report}>
      <View />
    </ComponentBoundary>
  );
  switch (placement) {
    case "composerStatus":
      contributeLayout(lifetime, "composer.status", { id, component: PlacedComponent });
      lifetime.add(TOOL_STANDING_SURFACE, id, { key: "set_plan" });
      return;
    case "goalEditor":
      contributeLayout(lifetime, "goal.editor", { id, component: PlacedComponent });
      return;
    case "transcriptRail":
      contributeLayout(lifetime, "chat.transcript.rail", { id, component: PlacedComponent });
      return;
    case "transcriptSearch":
      contributeLayout(lifetime, "chat.search", { id, component: PlacedComponent });
      return;
    case "customThemeEditor":
      contributeLayout(lifetime, "settings.appearance.customColors", {
        id,
        component: PlacedComponent,
      });
      return;
    case "messageAction":
      contributeLayout(lifetime, "message.actions", { id, order: 15, component: PlacedComponent });
      return;
    case "workspaceChangesAction":
      contributeLayout(lifetime, "session.summary.changes", { id, component: PlacedComponent });
      return;
    case "sessionSummary":
      contributeLayout(lifetime, "session.summary", { id, component: PlacedComponent });
      return;
    case "sharedClientEffect":
      lifetime.add(
        SHARED_CLIENT_EFFECT,
        {
          id,
          group: tupleKey(installation.selected.name, entry.id),
          title: entry.title,
          component: PlacedComponent,
        },
        { key: id },
      );
      return;
    case "clientEffect":
      contributeLayout(lifetime, "app.overlay", { id, component: PlacedComponent });
      return;
    case "settingsPane":
      lifetime.add(
        SETTINGS_PANE,
        {
          id,
          label: { text: entry.title },
          localizedTitles: entry.localizedTitles,
          keywords: [{ text: entry.title }, { text: entry.id }],
          material: entry.material,
          intent: entry.settingsIntent,
          group: settingsGroupForIntent(entry.settingsIntent),
          component: PlacedComponent,
        },
        { key: id },
      );
      return;
    default:
      contributeWorkspaceView(target, PlacedComponent, workspace);
  }
}

function contributeWorkspaceView(
  { lifetime, installation, entry, id }: PackageComponent,
  component: ComponentType,
  workspace: WorkspaceAccess,
) {
  if (entry.toolCategory) {
    lifetime.add(
      TOOL_VIEW_OPENER,
      {
        id,
        predicate: (tool) => tool.category === entry.toolCategory,
        label: () => ({
          text: localizedText(entry.title, entry.localizedTitles, activeLocale()),
        }),
        open: (tool, origin) => {
          lifetime.lifetime.signal.throwIfAborted();
          openWorkspaceViewAtPath(workspace, id, tool.fnKind === "path" ? tool.fn : "", origin);
        },
      },
      { key: id },
    );
  }
  lifetime.add(
    WORKSPACE_VIEW,
    {
      id,
      ...installedWorkspaceViewTitle(installation, entry),
      release: releaseID(installation),
      ...workspaceViewDestination(entry),
      component,
    },
    { key: id },
  );
}

export function contributeThemes(
  themeAccess: ThemeAccess,
  lifetime: ContributionScope,
  installation: InstalledPackage,
) {
  const release = installation.release;
  for (const theme of release.themes) {
    const { background, foreground, accent, muted, border } = theme.colors;
    contributePaletteTheme(themeAccess.preference, lifetime, {
      id: packageScopedId(installation.id, theme.id),
      label: { text: `${release.summary.title} · ${theme.title}` },
      scheme: theme.scheme,
      palette: { background, foreground, accent, muted, border },
    });
  }
}

export function localeSources(client: FlameClient, admitted: InstalledPackage[]) {
  return admitted.flatMap((installation) =>
    installation.release.locales.map((locale) => {
      const request = {
        installationId: installation.id,
        release: installation.selected.digest,
        tag: locale.tag,
      };
      return {
        key: JSON.stringify([request.installationId, request.release, request.tag]),
        tag: locale.tag,
        title: locale.title,
        load: async (signal: AbortSignal) =>
          (await client.plugins.readLocale(request, signal)).messages,
      };
    }),
  );
}
