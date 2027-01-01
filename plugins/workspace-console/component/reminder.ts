import { useEffect, useRef, useState } from "react";
import {
  failureText,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";

/** Notifies the reader once, when the command that runs now has ended. */
export function useCompletionReminder(
  context: WorkbenchContext,
  ready: boolean,
  onFeedback: (text: string) => void,
  t: Translate,
) {
  const active = useRef<AbortController | null>(null);
  const [isArmed, setArmed] = useState(false);
  const [isAsking, setAsking] = useState(false);
  function cancel() {
    active.current?.abort();
    active.current = null;
    setArmed(false);
    setAsking(false);
  }
  useEffect(() => {
    if (!ready) cancel();
    return () => active.current?.abort();
  }, [ready, context.signal]);

  async function toggle() {
    if (active.current) return cancel();
    const attempt = new AbortController();
    active.current = attempt;
    setAsking(true);
    onFeedback("");
    const refusal = await context.notifications.requestAuthorization().then(
      (permission) => (permission === "granted" ? undefined : t("noNotify")),
      (error: unknown) => failureText(error, t, t("noNotify")),
    );
    if (attempt.signal.aborted) return;
    if (refusal === undefined) {
      setArmed(true);
      setAsking(false);
    } else {
      cancel();
      onFeedback(refusal);
    }
  }

  function remind(status: number) {
    if (!active.current) return;
    cancel();
    if (!isArmed || !context.sessionId) return;
    const channel = context.notifications;
    void channel
      .send({
        id: crypto.randomUUID(),
        sessionId: context.sessionId,
        title: channel.applicationName + " · " + t("terminal"),
        body: t("finished") + " · " + t("status") + " " + status,
      })
      .then((sent) => {
        if (!sent && !context.signal.aborted) onFeedback(t("noNotify"));
      })
      .catch((error) => {
        if (!context.signal.aborted) {
          onFeedback(failureText(error, t, t("noNotify")));
        }
      });
  }
  return { isArmed, isAsking, toggle, remind };
}
