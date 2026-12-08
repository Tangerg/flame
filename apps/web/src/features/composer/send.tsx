import { useComposer } from "@/features/composer/public/composer";
import { use } from "react";
import { ComposerImageDelivery } from "@/features/composer/ui/composerImageDelivery";
import { iconGlyph } from "@/ui/icons/index";
import { Button, IconButton } from "@flame/ui";
import { Icon } from "@/ui/index";
import {
  useCurrentRootMaterial,
  useRunCancellationPending,
  useStopCurrentRootRun,
} from "@/features/agent/public/run";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { captureComposerFocus } from "@/features/composer/public/focus";
import { composerActionLayout } from "@/features/composer/application/composerActionLayout";
import { useSubmitComposer } from "@/features/composer/ui/useSubmitComposer";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useCanSendToAgent } from "@/features/agent/public/input";
import { useActiveSessionId } from "@/features/agent/public/session";
function SendButton() {
  const composerAccess = useComposer();

  const t = useT();
  const hasInput = composerAccess.useHasInput();
  const attachmentsReady = composerAccess.useAttachmentsReady();
  const readingImages = composerAccess.useReadingImages();
  const submit = useSubmitComposer();
  const deliveryPending = composerAccess.useInputDeliveryPending();
  const stop = useStopCurrentRootRun();
  const root = useCurrentRootMaterial();
  const stopping = useRunCancellationPending(root.runId);
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const agentCanSend = useCanSendToAgent();
  const activeSessionId = useActiveSessionId();
  const { warningId } = use(ComposerImageDelivery);
  const canSend =
    runtimeAvailable && agentCanSend && attachmentsReady && !deliveryPending && !warningId;

  const layout = composerActionLayout({
    running: root.running,
    waiting: root.status === "waiting" || (root.status === "finished" && stopping),
    hasInput,
  });

  const stopButton = (primary: boolean) => (
    <IconButton
      icon={iconGlyph("stop")}
      iconSize={16}
      focusableWhenDisabled
      disabled={!stop || !runtimeAvailable || stopping}
      aria-busy={stopping}
      aria-label={t(stopping ? "composer.action.stopping" : "composer.action.stop")}
      tooltipSide="inline-end"
      onClick={() => {
        const restoreFocus = captureComposerFocus(composerAccess);
        if (stop?.()) restoreFocus();
      }}
      variant={primary ? "primary" : "ghost"}
      press={primary ? "nudge" : "scale"}
      styles={composerStyles.cornerAction}
    />
  );

  const sendButton = (label: string, enabled: boolean) => (
    <IconButton
      icon={iconGlyph("arrow-up")}
      iconSize={16}
      focusableWhenDisabled
      disabled={!enabled}
      aria-busy={deliveryPending || readingImages}
      aria-label={label}
      aria-describedby={warningId}
      tooltipSide="inline-end"
      onClick={submit}
      variant="primary"
      press="nudge"
      styles={composerStyles.cornerAction}
    />
  );

  // While a run is going the arrow joins that run instead of starting one, so it says so.
  const steerButton = (
    <Button
      variant="primary"
      size="md"
      press="nudge"
      styles={composerStyles.cornerAction}
      data-composer-steer=""
      focusableWhenDisabled
      disabled={!canSend}
      aria-busy={deliveryPending || readingImages}
      aria-label={t("composer.action.steer")}
      aria-describedby={warningId}
      onClick={submit}
    >
      <Icon name="arrow-up" size="md" />
      {t("composer.action.steerShort")}
    </Button>
  );

  return (
    <>
      {layout.submit === "steer" && steerButton}
      {layout.submit === "send" &&
        sendButton(
          activeSessionId ? t("composer.action.send") : t("composer.folder.required"),
          canSend && hasInput,
        )}
      {layout.stop && stopButton(layout.stop === "emphasized")}
    </>
  );
}

export const composerSend = definePlugin({
  name: "flame.builtin.composer-send",
  setup(ctx) {
    contributeLayout(ctx.contributions, "composer.toolbar.end", {
      id: "send",
      order: 100,
      component: SendButton,
    });
  },
});
