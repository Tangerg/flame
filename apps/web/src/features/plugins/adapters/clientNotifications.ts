import type {
  WorkbenchContext,
  ComponentNotification,
  ComponentReference,
  SystemNotificationChannel,
} from "@flame/component-sdk";
import type { ContributionScope } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import type { AgentAccess } from "@/features/agent/public/agent";
import { describeRunFailure } from "@/features/agent/public/run";
import type { NotificationAccess } from "@/features/notifications/public/notifier";
import { t } from "@/lib/i18n/index";
import { packageId } from "@/features/plugins/application/packages";

function ownSubscription(
  signal: AbortSignal,
  start: (active: () => boolean) => () => void,
): () => void {
  signal.throwIfAborted();
  let active = true;
  const unsubscribe = start(() => active && !signal.aborted);
  const stop = () => {
    if (!active) return;
    active = false;
    signal.removeEventListener("abort", stop);
    unsubscribe();
  };
  signal.addEventListener("abort", stop, { once: true });
  return stop;
}

export function createComponentNotifications(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  access: NotificationAccess,
): SystemNotificationChannel {
  const notifier = access.notifier;
  const run = <T>(operation: () => Promise<T>): Promise<T> => {
    signal.throwIfAborted();
    return lifetime.lifetime.track(async () => {
      const result = await operation();
      signal.throwIfAborted();
      return result;
    });
  };
  return Object.freeze({
    applicationName: access.productName,
    authorization: notifier.authorization,
    subscribe: (listener: () => void) =>
      ownSubscription(signal, (active) =>
        notifier.subscribeAuthorization(() => {
          if (!active()) return;
          try {
            listener();
          } catch (error) {
            reportPluginError(packageId(component.installationId), "events", error);
          }
        }),
      ),
    refreshAuthorization: () => run(notifier.refreshNotificationAuthorization),
    requestAuthorization: () => run(notifier.requestNotificationAuthorization),
    send: (notification: ComponentNotification) =>
      run(() =>
        notifier.sendSystemNotification({
          id: JSON.stringify([component.installationId, component.componentId, notification.id]),
          title: notification.title,
          body: notification.body,
          target: notification.sessionId,
        }),
      ),
  });
}

export function createComponentSettlementSubscription(
  lifetime: ContributionScope,
  signal: AbortSignal,
  component: ComponentReference,
  subscribe: AgentAccess["subscribeRootRunSettlements"],
): WorkbenchContext["subscribeRootRunSettlements"] {
  return (listener) =>
    ownSubscription(signal, (active) =>
      subscribe((settlement) => {
        if (!active()) return;
        const work = lifetime.lifetime.track(async () => {
          signal.throwIfAborted();
          await listener(
            Object.freeze({
              sessionId: settlement.sessionId,
              status: settlement.status,
              errorMessage: settlement.failure
                ? describeRunFailure(t, settlement.failure).headline
                : null,
              ...(settlement.failure?.type === "lost" ? { outcomeUnconfirmed: true as const } : {}),
            }),
            signal,
          );
        });
        void work.catch((error: unknown) => {
          if (!signal.aborted) {
            reportPluginError(packageId(component.installationId), "events", error);
          }
        });
      }),
    );
}
