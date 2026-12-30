import { COMPOSITION_SAMPLES } from "./scenarios/compositionFixtureStates";
import { COMPUTER_FIXTURE_VARIANTS } from "./scenarios/computerFixtureStates";
import { VISUAL_AGENT_SCENARIOS } from "./scenarios/agentFixtureStates";
import { VISUAL_WORK_INDEX_SCENARIOS } from "./scenarios/shellFixtureStates";
import {
  VISUAL_SETTINGS_SCENARIOS,
  VISUAL_WORKSPACE_SCENARIOS,
} from "./scenarios/workspaceFixtureStates";
import { businessMessages as messages } from "./businessMessages";
import { attachmentVariants, referenceVariants } from "./businessVariants";
import { foundationGroups } from "./foundationMessages";
import type { LabStory, SceneVariant } from "./story";

function variantsFrom<T extends readonly [unknown, ...unknown[]]>(
  values: T,
  variant: (value: T[number]) => SceneVariant,
): readonly [SceneVariant, ...SceneVariant[]] {
  return [variant(values[0]), ...values.slice(1).map(variant)];
}

const scene = { kind: "scene", group: messages.scenes } as const;

export const businessStories: readonly LabStory[] = [
  {
    kind: "advanced",
    id: "business-references",
    ...messages.stories.references,
    group: foundationGroups.reading,
    source: "apps/web/src/features/chat/message/ui/markdown/MarkdownRenderer.tsx",
    fit: "column",
    variants: referenceVariants,
    load: () =>
      import("./businessReferences").then((module) => ({ default: module.ReferencesExample })),
  },
  {
    kind: "advanced",
    id: "business-attachments",
    ...messages.stories.attachments,
    group: foundationGroups.attachments,
    source: "apps/web/src/features/composer/ui/ComposerAttachments.tsx",
    fit: "column",
    variants: attachmentVariants,
    load: () =>
      import("./businessAttachments").then((module) => ({ default: module.AttachmentsExample })),
  },
  {
    ...scene,
    id: "business-agent-scenarios",
    ...messages.stories.agent,
    source: "apps/web/lab/scenarios/installVisualAgentFixture.ts",
    variants: [
      ...variantsFrom(VISUAL_AGENT_SCENARIOS, ({ id, title }) => ({
        id,
        title,
        target: { fixture: "agent", state: id },
      })),
      {
        id: "file-list-error",
        title: { en: "File suggestions: failed listing", "zh-CN": "文件候选：列表加载失败" },
        target: { fixture: "agent", state: "idle", fileList: "error" },
      },
      {
        id: "file-list-loading",
        title: { en: "File suggestions: loading", "zh-CN": "文件候选：正在加载列表" },
        target: { fixture: "agent", state: "idle", fileList: "loading" },
      },
    ],
  },
  {
    ...scene,
    id: "business-workspace-scenarios",
    ...messages.stories.workspace,
    source: "apps/web/lab/scenarios/installVisualWorkspaceFixture.ts",
    variants: variantsFrom(VISUAL_WORKSPACE_SCENARIOS, ({ id, title }) => ({
      id,
      title,
      target: { fixture: "workspace", state: id },
    })),
  },
  {
    ...scene,
    id: "business-settings-scenarios",
    ...messages.stories.settings,
    source: "apps/web/src/features/settings/public/SettingsPage.tsx",
    variants: variantsFrom(VISUAL_SETTINGS_SCENARIOS, ({ id, title }) => ({
      id,
      title,
      target: { fixture: "workspace", state: "settings", pane: id },
    })),
  },
  {
    ...scene,
    id: "business-shell-scenarios",
    ...messages.stories.shell,
    source: "apps/web/lab/scenarios/installVisualShellFixture.ts",
    variants: variantsFrom(VISUAL_WORK_INDEX_SCENARIOS, ({ id, title }) => ({
      id,
      title,
      target: { fixture: "shell", state: id },
    })),
  },
  {
    ...scene,
    id: "business-computer",
    ...messages.stories.computer,
    source: "apps/web/lab/scenarios/computerConsoleFixture.tsx",
    variants: variantsFrom(COMPUTER_FIXTURE_VARIANTS, ({ id, title }) => ({
      id,
      title,
      target: { fixture: "computer", state: id },
    })),
  },
  {
    ...scene,
    id: "business-composition",
    ...messages.stories.composition,
    source: "apps/web/lab/scenarios/compositionBaseline.tsx",
    variants: variantsFrom(COMPOSITION_SAMPLES, ({ id, frames }) => ({
      id,
      title: {
        en: frames === 1 ? "1 frame" : `${frames} frames`,
        "zh-CN": `${frames} 层`,
      },
      target: { fixture: "composition", state: id },
    })),
  },
];
