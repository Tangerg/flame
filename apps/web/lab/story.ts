import type { ComponentType } from "react";
import type { CompositionFixtureState } from "./scenarios/compositionFixtureStates";
import type { ComputerFixtureState } from "./scenarios/computerFixtureStates";
import type { VisualAgentState } from "./scenarios/agentFixtureStates";
import type { VisualFileListState } from "./scenarios/agentFixtureFacts";
import type { VisualWorkIndexState } from "./scenarios/shellFixtureStates";
import type { VisualSettingsPane, VisualWorkspaceState } from "./scenarios/workspaceFixtureStates";

export type LabLocale = "zh-CN" | "en";
export type LabText = Readonly<Record<LabLocale, string>>;
export type LabPanel = "foundation" | "business";
export const LAB_LEVELS = ["all", "basic", "advanced"] as const;
export type LabLevel = (typeof LAB_LEVELS)[number];
export type LabMotion = "off" | "full";
export type ObservationValue = string | number | boolean | null;

export interface LabExampleProps {
  readonly variant: string;
  readonly locale: LabLocale;
  readonly observe: (name: string, value?: ObservationValue) => void;
}

export interface LabVariant {
  readonly id: string;
  readonly title: LabText;
}

export type LabFixtureTarget =
  | { readonly fixture: "foundation"; readonly state: "default" }
  | { readonly fixture: "atoms"; readonly state: "default" | "input-contracts" }
  | { readonly fixture: "computer"; readonly state: ComputerFixtureState }
  | { readonly fixture: "composition"; readonly state: CompositionFixtureState }
  | {
      readonly fixture: "agent";
      readonly state: VisualAgentState;
      readonly fileList?: VisualFileListState;
    }
  | { readonly fixture: "shell"; readonly state: VisualWorkIndexState }
  | {
      readonly fixture: "workspace";
      readonly state: VisualWorkspaceState;
      readonly pane?: VisualSettingsPane;
    };

interface StoryDescription<V extends LabVariant> {
  readonly id: string;
  readonly title: LabText;
  readonly summary: LabText;
  readonly group: LabText;
  readonly source: string;
  readonly width: number;
  readonly height: number;
  readonly variants: readonly [V, ...V[]];
}

interface ComponentStory extends StoryDescription<LabVariant> {
  readonly kind: "component";
  readonly load: () => Promise<{ default: ComponentType<LabExampleProps> }>;
}

export interface FixtureVariant extends LabVariant {
  readonly target: LabFixtureTarget;
}

interface FixtureStory extends StoryDescription<FixtureVariant> {
  readonly kind: "fixture";
  readonly panel: LabPanel;
}

export type LabStory =
  | (ComponentStory & { readonly panel: "foundation"; readonly level: Exclude<LabLevel, "all"> })
  | (ComponentStory & { readonly panel: "business" })
  | FixtureStory;

export function matchesLevel(story: LabStory, level: LabLevel) {
  return (
    level === "all" ||
    (story.kind === "component" && story.panel === "foundation" && story.level === level)
  );
}

export function localize(text: LabText, locale: LabLocale): string {
  return text[locale];
}
