import { createElement, type ReactNode } from "react";
import {
  isComponentDefinition,
  type CapturedToolResult,
  type ComponentDefinition,
  type PluginComponent,
} from "@flame/component-sdk";
import { type FlameClient } from "@flame/runtime-client";
import { definePlugin } from "@/extensions/definePlugin";
import { TOOL_RESULT_RENDERER } from "@/features/chat/public/tools/types";
import { InstalledToolResultComponent } from "@/features/plugins/ui/InstalledComponent";
import { RecordedToolComponent } from "@/features/plugins/ui/RecordedToolComponent";
import declaration from "../../../../plugins/tool-results/package/io.github.tangerg.flame/declaration.json";
import webDeclaration from "../../../../plugins/web/package/io.github.tangerg.flame/declaration.json";
import genuiDeclaration from "../../../../plugins/genui/package/io.github.tangerg.flame/declaration.json";
import { type PluginClientComponent } from "@flame/runtime-client/wire";
import { visualComponentProps } from "./installedComponentProps";
const released = import.meta.glob<Record<string, PluginComponent | ComponentDefinition>>(
  "../../../../plugins/{tool-results,web,genui}/package/**/components/component.js",
);

export async function visualToolResults(runtimeClient: () => FlameClient, genui = false) {
  const sources = new Map<string, PluginClientComponent[]>([
    ["tool-results", declaration.components as PluginClientComponent[]],
    ["web", webDeclaration.components as PluginClientComponent[]],
  ]);
  if (genui) sources.set("genui", genuiDeclaration.components as PluginClientComponent[]);
  const renderers: {
    key: string;
    declaration: PluginClientComponent;
    component: PluginComponent | ComponentDefinition;
  }[] = [];
  for (const [name, entries] of sources) {
    for (const entry of entries) {
      const load = released[`../../../../plugins/${name}/package/${entry.entry}`];
      if (!load) throw new Error(`${name} fixture requires its built release component`);
      const component = (await load())[entry.export];
      if (!component) throw new Error(`Missing ${entry.export} in ${name}`);
      renderers.push({ key: `${name}:${entry.id}`, declaration: entry, component });
    }
  }
  return definePlugin({
    name: "flame.visual.tool-results",
    setup(ctx) {
      for (const renderer of renderers) {
        const entry = renderer.declaration;
        if (
          !entry.selector ||
          entry.selector.type === "fileExtension" ||
          entry.placement !== "toolResultRenderer"
        )
          continue;
        const lifetime = ctx.contributions.child(renderer.key);
        const sources = visualComponentProps(runtimeClient(), lifetime, entry.id);
        const component = isComponentDefinition(renderer.component)
          ? renderer.component.create({
              runtimeIdentity: sources.runtime,
              component: sources.component,
              signal: sources.resources,
            })
          : renderer.component;
        const Result = ({
          toolResult,
          fallback,
        }: {
          toolResult: CapturedToolResult;
          fallback: ReactNode;
        }) =>
          createElement(InstalledToolResultComponent, {
            ...sources,
            toolResult,
            fallback,
            entry: component,
          });
        lifetime.add(
          TOOL_RESULT_RENDERER,
          {
            id: `visual:${renderer.key}`,
            title: { text: entry.title },
            inlineResult: entry.inlineResult,
            installationId: sources.component.installationId,
            selector: entry.selector,
            component: (props) =>
              createElement(RecordedToolComponent, {
                ...props,
                entry: Result,
              }),
          },
          { key: renderer.key },
        );
      }
    },
  });
}
