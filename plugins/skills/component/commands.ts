import { useEffect } from "react";
import {
  useRuntimeSnapshot,
  type PluginComponentProps,
} from "@flame/component-sdk";

/** Offers the Skills of the workspace by name while a message is written. */
export function SkillCommands({ context }: PluginComponentProps) {
  const { runtime, workspace, registerComposerSlashCommand } = context;
  const workspaceId = workspace?.workspaceId;
  // The Skills page tells why a list cannot be read.
  const { value: skills } = useRuntimeSnapshot(
    context,
    [{ name: "skills", ...(workspaceId && { workspaceId }) }],
    async (signal) => {
      if (!workspaceId) return [];
      const found = runtime.skills.discover({ workspaceId }, signal);
      return (await found.autoPagingToArray()).sort((a, b) =>
        a.name.localeCompare(b.name),
      );
    },
  );
  useEffect(() => {
    const registrations = (skills ?? []).map(({ name, description }) =>
      registerComposerSlashCommand({ command: `/${name}`, description }),
    );
    return () => {
      for (const unregister of registrations) {
        unregister();
      }
    };
  }, [registerComposerSlashCommand, skills]);
  return null;
}
