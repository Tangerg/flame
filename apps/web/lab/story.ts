import type { ComponentType } from "react";
import type { CompositionFixtureState } from "./scenarios/compositionFixtureStates";
import type { ComputerFixtureState } from "./scenarios/computerFixtureStates";
import type { VisualAgentState } from "./scenarios/agentFixtureStates";
import type { VisualFileListState } from "./scenarios/agentFixtureFacts";
import type { VisualWorkIndexState } from "./scenarios/shellFixtureStates";
import type { VisualSettingsPane, VisualWorkspaceState } from "./scenarios/workspaceFixtureStates";

export type LabLocale = "zh-CN" | "en";
export type LabText = Readonly<Record<LabLocale, string>>;
export type LabMotion = "off" | "full";
export const LAB_KINDS = ["basic", "advanced", "scene"] as const;
export type LabKind = (typeof LAB_KINDS)[number];
/** The stories the site lists: one kind of them, or all. */
export type LabShelf = LabKind | "all";
/** The room an example takes: its own content, a form column, or a column of text. */
export type LabFit = "content" | "column" | "reading";
export type ObservationValue = string | number | boolean | null;

export interface LabExampleProps {
  readonly variant: string;
  readonly locale: LabLocale;
  /** Reports what a component handed to its caller, where the example itself shows nothing. */
  readonly observe: (name: string, value?: ObservationValue) => void;
}

export interface LabVariant {
  readonly id: string;
  readonly title: LabText;
}

export type SceneTarget =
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

export interface SceneVariant extends LabVariant {
  readonly target: SceneTarget;
}

interface StoryDescription<V extends LabVariant> {
  readonly id: string;
  readonly title: LabText;
  readonly summary: LabText;
  readonly group: LabText;
  readonly source: string;
  readonly variants: readonly [V, ...V[]];
}

/** A component alone, live in the page. */
export interface ComponentStory extends StoryDescription<LabVariant> {
  readonly kind: Exclude<LabKind, "scene">;
  readonly fit: LabFit;
  readonly load: () => Promise<{ default: ComponentType<LabExampleProps> }>;
}

/** The product over recorded data, in a document of its own. */
export interface SceneStory extends StoryDescription<SceneVariant> {
  readonly kind: "scene";
}

export type LabStory = ComponentStory | SceneStory;

export function onShelf(story: LabStory, shelf: LabShelf) {
  return shelf === "all" || story.kind === shelf;
}

export function localize(text: LabText, locale: LabLocale): string {
  return text[locale];
}
