import * as stylex from "@stylexjs/stylex";
import { useComposer } from "@/features/composer/public/composer";
import { use } from "react";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { Button, Tooltip } from "@flame/ui";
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
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";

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
  const directory = useWorkingDirectory();
  const { warningId } = use(ComposerCapabilities);
  const ready = runtimeAvailable && attachmentsReady && !deliveryPending && !warningId;
  const canSend = ready && agentCanSend;
  const needsFolder = !activeSessionId && hasInput;
  const sending = deliveryPending || readingImages;

  const layout = composerActionLayout({
    running: root.running,
    waiting: root.status === "waiting" || (root.status === "finished" && stopping),
    hasInput,
  });

  const stopButton = (primary: boolean) => (
    <Tooltip>
      <Button
        focusableWhenDisabled
        disabled={!stop || !runtimeAvailable || stopping}
        isPending={stopping}
        aria-label={t(stopping ? "composer.action.stopping" : "composer.action.stop")}
        onClick={() => {
          const restoreFocus = captureComposerFocus(composerAccess);
          if (stop?.()) restoreFocus();
        }}
        variant={primary ? "primary" : "ghost"}
        isIconOnly
        {...stylex.props(composerStyles.cornerAction)}
        size="md"
      >
        <Icon name="stop" size="composer" full />
      </Button>
      <Tooltip.Content placement="end">
        {t(stopping ? "composer.action.stopping" : "composer.action.stop")}
      </Tooltip.Content>
    </Tooltip>
  );

  const sendButton = (label: string, enabled: boolean) => (
    <Tooltip>
      <Button
        focusableWhenDisabled
        disabled={!enabled}
        isPending={sending}
        aria-label={label}
        aria-describedby={warningId}
        aria-haspopup={needsFolder ? "dialog" : undefined}
        onClick={needsFolder ? () => directory.open() : submit}
        variant={enabled ? "primary" : "tertiary"}
        isIconOnly
        {...stylex.props(composerStyles.cornerAction)}
        size="md"
      >
        <Icon name={needsFolder ? "folder-open" : "arrow-up"} size="lg" full />
      </Button>
      <Tooltip.Content placement="end">{label}</Tooltip.Content>
    </Tooltip>
  );

  // While a run is going the arrow joins that run instead of starting one, so it says so.
  const steerButton = (
    <Button
      data-composer-steer=""
      focusableWhenDisabled
      disabled={!canSend}
      isPending={sending}
      aria-label={t("composer.action.steer")}
      aria-describedby={warningId}
      onClick={submit}
      variant="primary"
      size="md"
      {...stylex.props(composerStyles.cornerAction)}
    >
      {!sending && <Icon name="arrow-up" size="composer" full />}
      {t("composer.action.steerShort")}
    </Button>
  );

  return (
    <>
      {layout.submit === "steer" && steerButton}
      {layout.submit === "send" &&
        sendButton(
          activeSessionId ? t("composer.action.send") : t("composer.folder.required"),
          needsFolder ? ready : canSend && hasInput,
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
