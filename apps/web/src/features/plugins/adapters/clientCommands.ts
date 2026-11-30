import {
  type ClientCommand,
  type ComponentContext,
  type ComponentReference,
} from "@flame/component-sdk";
import { disposeSymbol } from "dougong";
import { type ContributionScope } from "@/extensions/definePlugin";
import { trackContributionIO } from "@/extensions/contributionIO";
import { reportPluginError } from "@/extensions/errors";
import { COMMAND } from "@/features/command/public/extensionPoints";
import { SLASH_COMMAND } from "@/features/composer/public/extensionPoints";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { failureMessage } from "@/lib/diagnostics";
import { packageId } from "@/features/plugins/adapters/packages";
import { pickTextFile } from "@/platform/pickTextFile";

export function createComposerSlashHintRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
): ComponentContext["registerComposerSlashHint"] {
  return ({ command, description }) => {
    signal.throwIfAborted();
    if (!/^\/[a-z][a-z0-9-]*$/.test(command) || !description.trim())
      throw new Error("A composer hint requires a slash command and description.");
    const contribution = lifetime.add(
      SLASH_COMMAND,
      { description: { text: description } },
      { key: command },
    );
    const stop = () => {
      signal.removeEventListener("abort", stop);
      contribution[disposeSymbol]();
    };
    signal.addEventListener("abort", stop, { once: true });
    return stop;
  };
}

export function createClientCommandRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  captureSessionId: () => string | undefined,
  notifications: NotificationFeed,
): ComponentContext["registerCommand"] {
  const registered = new Map<string, symbol>();
  const source = packageId(component.installationId);
  return (command: ClientCommand) => {
    signal.throwIfAborted();
    const { id: localId, label, combo, intent, run } = command;
    if (!localId.trim() || !label.trim() || (combo !== undefined && !combo.trim()))
      throw new Error("Client command IDs, labels and declared shortcuts must not be empty.");
    if (registered.has(localId))
      throw new Error(`Client command "${localId}" is already registered.`);
    const registration = Symbol(localId);
    registered.set(localId, registration);
    const execute = async () => {
      signal.throwIfAborted();
      if (registered.get(localId) !== registration)
        throw new Error("The client command has been withdrawn.");
      const sessionId = captureSessionId() || undefined;
      const message = await trackContributionIO(lifetime, async () =>
        run({
          sessionId,
          signal,
          pickTextFile: (accept) => pickTextFile(accept, signal),
        }),
      );
      if (message && !signal.aborted) notifications.show({ level: "success", message });
    };
    const contribution = lifetime.add(COMMAND, {
      id: JSON.stringify(["package", component.installationId, component.componentId, localId]),
      label: { text: label },
      combo,
      intent,
      run: () => {
        const work = execute();
        void work.catch((error: unknown) => {
          if (signal.aborted) return;
          reportPluginError(source, "command", error);
          notifications.notify("error", `${label}: ${failureMessage(error)}`, { source });
        });
        return work;
      },
    });
    const stop = () => {
      if (registered.get(localId) !== registration) return;
      registered.delete(localId);
      signal.removeEventListener("abort", stop);
      contribution[disposeSymbol]();
    };
    signal.addEventListener("abort", stop, { once: true });
    return stop;
  };
}
