import type {
  ClientCommand,
  ClientCommandInput,
  WorkbenchContext,
  ComponentReference,
  TextSelectionAction,
} from "@flame/component-sdk";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import type { ContributionScope } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import type { AgentAccess } from "@/features/agent/public/agent";
import { COMMAND } from "@/features/command/public/commands";
import { FOUND_MESSAGES_KEY } from "@/features/command/public/messageSearch";
import type { ComposerAccess } from "@/features/composer/public/composer";
import { SLASH_COMMAND } from "@/features/composer/public/extensionPoints";
import {
  captureTextSelection,
  TEXT_SELECTION_ACTION,
} from "@/features/composer/public/textSelection";
import type { NotificationFeed } from "@/features/notifications/public/notifications";
import { failureMessage } from "@/lib/diagnostics";
import { t } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { packageId } from "@/features/plugins/application/packages";
import { pickTextFile } from "@/platform/pickTextFile";

export function createTextSelectionActionRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  captureAddReference: ComposerAccess["captureAddReference"],
  notifications: NotificationFeed,
): WorkbenchContext["registerTextSelectionAction"] {
  const source = packageId(component.installationId);
  return (action) => {
    signal.throwIfAborted();
    if (!action.id.trim() || !action.label.trim()) {
      throw new Error("Text selection actions need an ID and label.");
    }
    const id = JSON.stringify([
      "package",
      component.installationId,
      component.componentId,
      "selection",
      action.id,
    ]);
    if (lookupExtensionByKey(TEXT_SELECTION_ACTION, id)) {
      throw new Error(`Text selection action "${action.id}" is already registered.`);
    }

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
      return selection ? () => entry.run(selection.invocation) : null;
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
      menu.remove();
      command.remove();
    };
    signal.addEventListener("abort", stop, { once: true });
    return stop;
  };
}

export function createComposerSlashCommandRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  notifications: NotificationFeed,
): WorkbenchContext["registerComposerSlashCommand"] {
  const source = packageId(component.installationId);
  return ({ command, description, starter, run }) => {
    signal.throwIfAborted();
    if (!/^\/[^\s/]+$/.test(command) || !description.trim()) {
      throw new Error("A composer command requires a slash name and a description.");
    }
    const suggestion = {
      command,
      description: { text: description },
      starter: starter === true,
    };
    const contribution = lifetime.add(
      SLASH_COMMAND,
      run
        ? {
            ...suggestion,
            run: async (invocation) => {
              try {
                await lifetime.lifetime.track(async () => run(invocation));
              } catch (error) {
                if (!signal.aborted) notifyCommandFailure(notifications, source, command, error);
              }
            },
          }
        : suggestion,
      { id: clientCommandId(component.installationId, component.componentId, command) },
    );
    const stop = () => {
      signal.removeEventListener("abort", stop);
      contribution.remove();
    };
    signal.addEventListener("abort", stop, { once: true });
    return stop;
  };
}

export function createMessageSearchRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
): WorkbenchContext["registerMessageSearch"] {
  return (search) => {
    signal.throwIfAborted();
    if (lookupExtensionByKey(DATA_PROVIDER, FOUND_MESSAGES_KEY)) {
      throw new Error("Another component already searches the messages.");
    }
    const contribution = lifetime.add(DATA_PROVIDER, {
      key: FOUND_MESSAGES_KEY,
      fetcher: (query, caller) =>
        lifetime.track(
          (reading) => search(requiredParams<string>(FOUND_MESSAGES_KEY, query), reading),
          caller,
        ),
    });
    const stop = () => {
      signal.removeEventListener("abort", stop);
      contribution.remove();
    };
    signal.addEventListener("abort", stop, { once: true });
    return stop;
  };
}

export function clientCommandId(installationId: string, componentId: string, localId: string) {
  return JSON.stringify(["package", installationId, componentId, localId]);
}

export function createClientCommandRegistration(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  agent: Pick<AgentAccess, "getActiveSessionId" | "getDraftPlace">,
  notifications: NotificationFeed,
): WorkbenchContext["registerCommand"] {
  const registered = new Map<string, symbol>();
  const source = packageId(component.installationId);
  return (command: ClientCommand) => {
    signal.throwIfAborted();
    const { id: localId, label, combo, run } = command;
    if (!localId.trim() || !label.trim() || (combo !== undefined && !combo.trim())) {
      throw new Error("Client command IDs, labels and declared shortcuts must not be empty.");
    }
    if (registered.has(localId)) {
      throw new Error(`Client command "${localId}" is already registered.`);
    }
    const registration = Symbol(localId);
    registered.set(localId, registration);
    const execute = async (initialInput?: ClientCommandInput) => {
      signal.throwIfAborted();
      if (registered.get(localId) !== registration) {
        throw new Error("The client command has been withdrawn.");
      }
      const sessionId = agent.getActiveSessionId() || undefined;
      const draftWorkspaceId = sessionId ? undefined : agent.getDraftPlace()?.folder?.workspaceId;
      const message = await lifetime.lifetime.track(async () =>
        run({
          sessionId,
          draftWorkspaceId,
          signal,
          initialInput,
          pickTextFile: (accept) => pickTextFile(accept, signal),
        }),
      );
      if (message && !signal.aborted) notifications.show({ level: "success", message });
    };
    const contribution = lifetime.add(COMMAND, {
      id: clientCommandId(component.installationId, component.componentId, localId),
      label: { text: label },
      combo,
      run: (initialInput) => {
        const work = execute(initialInput);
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
      contribution.remove();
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
  const reason = rpcErrorText(t, error) ?? failureMessage(error);
  notifications.notify("error", `${label}: ${reason}`, { source });
}
