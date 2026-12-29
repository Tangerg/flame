import { createElement, type ReactNode } from "react";
import type { CapturedFile } from "@flame/component-sdk";
import { fileComponentRuntime, type FlameClient } from "@flame/runtime-client";
import { definePlugin } from "@/extensions/definePlugin";
import { WORKSPACE_FILE_RENDERER } from "@/features/workspace/public/views";
import { InstalledFileComponent } from "@/features/plugins/ui/InstalledComponent";
import { RecordedFileComponent } from "@/features/plugins/ui/RecordedFileComponent";
import { Markdown } from "../../../../plugins/file-renderers/component/component";
import declaration from "../../../../plugins/file-renderers/package/io.github.tangerg.flame/declaration.json";
import { visualComponentProps } from "./installedComponentProps";
export function visualFileRenderers(runtimeClient: () => FlameClient) {
  return definePlugin({
    name: "flame.visual.file-renderers",
    setup(ctx) {
      for (const entry of declaration.components) {
        if (entry.placement !== "fileRenderer" || entry.selector?.kind !== "fileExtension") {
          continue;
        }
        const lifetime = ctx.contributions.child(entry.id);
        const sources = visualComponentProps(runtimeClient(), lifetime, entry.id);
        const File = ({ file, fallback }: { file: CapturedFile; fallback: ReactNode }) =>
          createElement(InstalledFileComponent, {
            ...sources,
            file,
            fallback,
            entry: ({ context: { component, signal, track }, locale }) =>
              createElement(Markdown, {
                context: {
                  component,
                  signal,
                  track,
                  file,
                  runtime: fileComponentRuntime(sources.runtime, file.source),
                },
                locale,
              }),
          });
        lifetime.add(
          WORKSPACE_FILE_RENDERER,
          {
            id: `visual:${entry.id}`,
            title: { text: entry.title },
            extension: entry.selector.name,
            component: (props) => createElement(RecordedFileComponent, { ...props, entry: File }),
          },
          { key: entry.id },
        );
      }
    },
  });
}
