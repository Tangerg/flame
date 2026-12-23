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
import { ASSISTANT_BLOCK_RENDERER } from "@/features/chat/public/assistantBlocks";
import {
  InstalledAssistantBlock,
  InstalledToolResultComponent,
} from "@/features/plugins/ui/InstalledComponent";
import { RecordedToolComponent } from "@/features/plugins/ui/RecordedToolComponent";
import declaration from "../../../../plugins/tool-results/package/io.github.tangerg.flame/declaration.json";
import webDeclaration from "../../../../plugins/web/package/io.github.tangerg.flame/declaration.json";
import genuiDeclaration from "../../../../plugins/genui/package/io.github.tangerg.flame/declaration.json";
import plansDeclaration from "../../../../plugins/plans/package/io.github.tangerg.flame/declaration.json";
import { type ResultShape } from "@flame/runtime-client/wire";
import { visualComponentProps } from "./installedComponentProps";
const released = import.meta.glob<Record<string, PluginComponent | ComponentDefinition>>(
  "../../../../plugins/{tool-results,web,plans,genui}/package/**/components/component.js",
);

export async function visualRenderers(runtimeClient: () => FlameClient, genui = false) {
  type Entry = (
    | typeof declaration.components
    | typeof webDeclaration.components
    | typeof plansDeclaration.components
    | typeof genuiDeclaration.components
  )[number];
  const sources = new Map<string, Entry[]>([
    ["tool-results", declaration.components],
    ["web", webDeclaration.components],
    ["plans", plansDeclaration.components],
  ]);
  if (genui) sources.set("genui", genuiDeclaration.components);
  const renderers: {
    key: string;
    declaration: Entry;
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
    name: "flame.visual.renderers",
    setup(ctx) {
      for (const renderer of renderers) {
        const entry = renderer.declaration;
        if (!entry.selector || entry.selector.type === "fileExtension") continue;
        const lifetime = ctx.contributions.child(renderer.key);
        const sources = visualComponentProps(runtimeClient(), lifetime, entry.id);
        const declared = entry.selector;
        const component = isComponentDefinition(renderer.component)
          ? renderer.component.create({
              runtimeIdentity: sources.runtime,
              component: sources.component,
              signal: sources.resources,
            })
          : renderer.component;
        if (entry.placement === "assistantBlockRenderer") {
          if (declared.type !== "markdownFence" || !declared.name)
            throw new Error("The assistant block fixture requires a fence name");
          lifetime.add(
            ASSISTANT_BLOCK_RENDERER,
            {
              id: `visual:${renderer.key}`,
              title: { text: entry.title },
              language: declared.name,
              component: (props) =>
                createElement(InstalledAssistantBlock, { ...sources, ...props, entry: component }),
            },
            { key: renderer.key },
          );
          continue;
        }
        if (entry.placement !== "toolResultRenderer") continue;
        const selector =
          "server" in declared
            ? {
                kind: "mcpTool" as const,
                name: declared.name,
                serverId: `installation:${sources.component.installationId}:${declared.server}`,
              }
            : "shape" in declared
              ? { kind: "resultShape" as const, shape: declared.shape as ResultShape }
              : { kind: "builtInTool" as const, name: declared.name };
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
            inlineResult: "inlineResult" in entry && entry.inlineResult === true,
            installationId: sources.component.installationId,
            selector,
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
