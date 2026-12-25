import { use, useEffect } from "react";
import { useAgentInputAvailability } from "@/features/agent/public/input";
import { useActiveSessionId, useDraftPlace } from "@/features/agent/public/session";
import { type SendReadiness } from "@/features/composer/application/submitComposer";
import { useComposer } from "@/features/composer/public/composer";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { useSubmitComposer } from "@/features/composer/ui/useSubmitComposer";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";

export function useSendReadiness(warned: boolean): SendReadiness {
  const composer = useComposer();
  const attachmentsReady = composer.useAttachmentsReady();
  const readingImages = composer.useReadingImages();
  const delivering = composer.useInputDeliveryPending();
  const reachable = useRuntimeCommandsAvailable();
  const { allowed, pending } = useAgentInputAvailability();
  const sessionId = useActiveSessionId();
  const placed = useDraftPlace() !== null;
  if (warned || !(allowed || pending) || !(attachmentsReady || readingImages)) return "refused";
  return reachable && allowed && !delivering && attachmentsReady && (sessionId || placed)
    ? "ready"
    : "waiting";
}

/** Sends what was held, once nothing is missing any more. */
export function HeldSend() {
  const held = useComposer().useSendHeld();
  const { readiness } = use(ComposerCapabilities);
  const submit = useSubmitComposer();
  useEffect(() => {
    if (held && readiness === "ready") submit();
  }, [held, readiness, submit]);
  return null;
}
