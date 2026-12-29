import { useEffect } from "react";
import { canonicalJSON } from "@frame/sdk/json";
import {
  useContextState,
  type WorkbenchContext,
  type PluginComponent,
} from "@flame/component-sdk";
import type { Source } from "@flame/runtime-client/wire";
import { Button } from "@flame/ui/button";
import { Panel, PanelTitle } from "@flame/ui";

type Board =
  | { error: string }
  | { frames: Source[]; summaries: Source[]; selected: Source | undefined };

export function CompositionBoard({ context }: { context: WorkbenchContext }) {
  const [board, setBoard] = useContextState<Board>(context);
  const { installationId, release } = context.component;
  useEffect(() => {
    const controller = new AbortController();
    const signal = AbortSignal.any([controller.signal, context.signal]);
    const point = (pointId: string) =>
      context.runtime.bindings.point(
        {
          owner: { installationId, release },
          pointId,
          target: { scope: "installation", reference: installationId },
          attributes: {},
        },
        signal,
      );
    const read = async () => {
      const [frames, summaries] = await Promise.all([
        point("frames"),
        point("summary"),
      ]);
      if (signal.aborted) return;
      setBoard((previous) => {
        const chosen =
          previous && "selected" in previous ? previous.selected : undefined;
        const choices = summaries.matches.map(({ source }) => source);
        return {
          frames: frames.matches.map(({ source }) => source).reverse(),
          summaries: choices,
          selected:
            chosen &&
            choices.find(
              (source) => canonicalJSON(source) === canonicalJSON(chosen),
            ),
        };
      });
    };
    void context
      .track(async () => {
        const subscription = await context.runtime.runtime.watch(
          { topics: [{ name: "bindings" }] },
          signal,
        );
        const events = subscription.events[Symbol.asyncIterator]();
        try {
          await read();
          while (!signal.aborted && !(await events.next()).done) {
            await read();
          }
          if (!signal.aborted) {
            throw new Error("Binding observation ended unexpectedly");
          }
        } finally {
          await events.return?.();
        }
      })
      .catch((error: unknown) => {
        if (!signal.aborted) {
          setBoard({
            error: error instanceof Error ? error.message : String(error),
          });
        }
      });
    return () => controller.abort();
  }, [context, installationId, release, setBoard]);
  if (!board) return <p role="status">Loading composition</p>;
  if ("error" in board) return <p role="status">{board.error}</p>;
  const target = { scope: "installation", reference: installationId };
  return (
    <Panel label="Plugin composition">
      <PanelTitle>Plugin composition</PanelTitle>
      {board.summaries.map((entry) => (
        <Button
          key={canonicalJSON(entry)}
          onClick={() => setBoard({ ...board, selected: entry })}
        >
          Use {entry.contributionId}
        </Button>
      ))}
      {context.compose({
        pointId: "summary",
        target,
        attributes: {},
        order: board.selected ? [board.selected] : [],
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
