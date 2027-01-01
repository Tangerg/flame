import { useState } from "react";
import { canonicalJSON } from "@frame/sdk/json";
import {
  type PluginComponent,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Button, Panel, PanelTitle } from "@flame/ui";

export function CompositionBoard({ context }: { context: WorkbenchContext }) {
  const { installationId, release } = context.component;
  const target = { scope: "installation", reference: installationId } as const;
  const { value: board, error } = useRuntimeSnapshot(
    context,
    [{ name: "bindings" }],
    async (signal) => {
      const sourcesOf = async (pointId: string) => {
        const owner = { installationId, release };
        const { matches } = await context.runtime.bindings.point(
          { owner, pointId, target, attributes: {} },
          signal,
        );
        return matches.map(({ source }) => source);
      };
      const [frames, summaries] = await Promise.all([
        sourcesOf("frames"),
        sourcesOf("summary"),
      ]);
      return { frames: frames.reverse(), summaries };
    },
  );
  const [chosen, choose] = useState<string>();
  if (error !== undefined) {
    return (
      <p role="status">
        {error instanceof Error ? error.message : String(error)}
      </p>
    );
  }
  if (!board) return <p role="status">Loading composition</p>;
  return (
    <Panel label="Plugin composition">
      <PanelTitle>Plugin composition</PanelTitle>
      {board.summaries.map((entry) => (
        <Button
          key={canonicalJSON(entry)}
          onClick={() => choose(canonicalJSON(entry))}
        >
          Use {entry.contributionId}
        </Button>
      ))}
      {context.compose({
        pointId: "summary",
        target,
        attributes: {},
        order: board.summaries.filter(
          (entry) => canonicalJSON(entry) === chosen,
        ),
      })}
      {context.compose({
        pointId: "frames",
        target,
        attributes: {},
        order: board.frames,
        children: context.compose({
          pointId: "panels",
          target,
          attributes: {},
          input: { title: "Inspected board" },
          children: <p>Consumer content</p>,
        }),
      })}
    </Panel>
  );
}

export const Inspector: PluginComponent<
  { title: string },
  { label: string }
> = ({ input, contribution }) => (
  <p>
    {contribution?.label}: {input?.title}
  </p>
);
