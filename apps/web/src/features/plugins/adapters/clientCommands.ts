import {
  type ClientCommand,
  type ComponentContext,
  type ComponentReference,
  type TextSelectionAction,
} from "@flame/component-sdk";
import { disposeSymbol } from "dougong";
import { normalizeHotkey } from "@tanstack/hotkeys";
import { type ContributionScope } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { COMMAND } from "@/features/command/public/commands";
import { WORKBENCH_SEARCH_COMBO } from "@/features/command/menu/public/commandMenu";
import type { ComposerAccess } from "@/features/composer/public/composer";
import { SLASH_COMMAND } from "@/features/composer/public/extensionPoints";
import {
  captureTextSelection,
  TEXT_SELECTION_ACTION,
} from "@/features/composer/public/textSelection";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { failureMessage } from "@/lib/diagnostics";
import { packageId } from "@/features/plugins/adapters/packages";
import { pickTextFile } from "@/platform/pickTextFile";

export function createTextSelectionActionRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  captureAddReference: ComposerAccess["captureAddReference"],
  notifications: NotificationFeed,
): ComponentContext["registerTextSelectionAction"] {
  const source = packageId(component.installationId);
  return (action) => {
    signal.throwIfAborted();
    if (!action.id.trim() || !action.label.trim())
      throw new Error("Text selection actions need an ID and label.");
    const id = JSON.stringify([
      "package",
      component.installationId,
      component.componentId,
      "selection",
      action.id,
    ]);
    if (lookupExtensionByKey(TEXT_SELECTION_ACTION, id))
      throw new Error(`Text selection action "${action.id}" is already registered.`);

    const available = () =>
      !signal.aborted && lookupExtensionByKey(TEXT_SELECTION_ACTION, id) === entry;
    const entry: TextSelectionAction = {
      ...action,
      id,
      run(invocation) {
        if (!available()) return;
        try {
          action.run({
            ...invocation,
            composer: {
              addReference: (reference) =>
                available() && invocation.composer.addReference(reference),
            },
          });
        } catch (error) {
          notifyCommandFailure(notifications, source, action.label, error);
        }
      },
    };
    const prepare = () => {
      const selection = captureTextSelection(captureAddReference);
      return selection ? () => entry.run(selection) : null;
    };
    const menu = lifetime.add(TEXT_SELECTION_ACTION, entry);
    const command = lifetime.add(COMMAND, {
      id,
      label: { text: action.label },
      combo: action.combo,
      run: () => prepare()?.(),
      prepareForMenu: prepare,
    });
    const stop = () => {
      signal.removeEventListener("abort", stop);
      menu[disposeSymbol]();
      command[disposeSymbol]();
    };
    signal.addEventListener("abort", stop, { once: true });
    return stop;
  };
}

export function createComposerSlashHintRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
): ComponentContext["registerComposerSlashHint"] {
  return ({ command, description, starter }) => {
    signal.throwIfAborted();
    if (!/^\/[a-z][a-z0-9-]*$/.test(command) || !description.trim())
      throw new Error("A composer hint requires a slash command and description.");
    const contribution = lifetime.add(
      SLASH_COMMAND,
      { description: { text: description }, starter: starter === true },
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
      const message = await lifetime.lifetime.track(async () =>
        run({
          sessionId,
          signal,
          pickTextFile: (accept) => pickTextFile(accept, signal),
        }),
      );
      if (message && !signal.aborted) notifications.show({ level: "success", message });
    };
    const usesWorkbenchSearchShortcut =
      intent === "searchSessions" &&
      combo !== undefined &&
      normalizeHotkey(combo) === normalizeHotkey(WORKBENCH_SEARCH_COMBO);
    const contribution = lifetime.add(COMMAND, {
      id: JSON.stringify(["package", component.installationId, component.componentId, localId]),
      label: { text: label },
      combo: usesWorkbenchSearchShortcut ? undefined : combo,
      run: () => {
        const work = execute();
        void work.catch((error: unknown) => {
          if (signal.aborted) return;
          notifyCommandFailure(notifications, source, label, error);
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

function notifyCommandFailure(
  notifications: NotificationFeed,
  source: ReturnType<typeof packageId>,
  label: string,
  error: unknown,
) {
  reportPluginError(source, "command", error);
  notifications.notify("error", `${label}: ${failureMessage(error)}`, { source });
}
