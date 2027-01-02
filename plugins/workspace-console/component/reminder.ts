import { useSyncExternalStore } from "react";
import {
  failureText,
  type Translate,
  useContextState,
  type WorkbenchContext,
} from "@flame/component-sdk";

/**
 * Notifies the reader once, when what runs now has ended. The wish outlasts a
 * refusal by the system, so it holds as soon as notifications are allowed.
 */
export function useCompletionReminder(
  context: WorkbenchContext,
  onFailure: (text: string) => void,
  t: Translate,
) {
  const { notifications: channel, sessionId, signal } = context;
  const permission = useSyncExternalStore(
    channel.subscribe,
    channel.authorization,
  );
  const [wish, setWish] = useContextState<"asking" | "answered">(context);
  const isAllowed = permission === "granted";

  function fail(error: unknown) {
    if (!signal.aborted) onFailure(failureText(error, t, t("noNotify")));
  }

  const cancel = () => setWish(undefined);
  function arm() {
    setWish((current) => current ?? "asking");
    void channel.requestAuthorization().then(
      () => setWish((current) => current && "answered"),
      (error: unknown) => {
        cancel();
        fail(error);
      },
    );
  }

  function remind(status: number) {
    cancel();
    if (!wish || !isAllowed || !sessionId) return;
    void channel
      .send({
        id: crypto.randomUUID(),
        sessionId,
        title: channel.applicationName + " · " + t("terminal"),
        body: t("finished") + " · " + t("status") + " " + status,
      })
      .then((isSent) => {
        if (!isSent) onFailure(t("noNotify"));
      }, fail);
  }
  return {
    isArmed: wish !== undefined && isAllowed,
    isRefused: wish === "answered" && !isAllowed,
    arm,
    cancel,
    remind,
  };
}
