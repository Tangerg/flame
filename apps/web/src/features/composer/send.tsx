import * as stylex from "@stylexjs/stylex";
import { useComposer } from "@/features/composer/public/composer";
import { use, useCallback } from "react";
import { motion } from "motion/react";
import { formatForDisplay, normalizeHotkey } from "@tanstack/hotkeys";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { useMotion } from "@/lib/motion";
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
import { captureComposerFocus, focusComposer } from "@/features/composer/public/focus";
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
  const bindings = useExtensionPoint(COMPOSER_KEY_BINDING);
  const ready = runtimeAvailable && attachmentsReady && !deliveryPending && !warningId;
  const canSend = ready && agentCanSend;
  const needsFolder = !activeSessionId && hasInput;
  const sending = deliveryPending || readingImages;

  const { glyphSwapTransition } = useMotion();
  const releaseAction = useCallback(
    (slot: HTMLDivElement | null) => {
      if (!slot) return;
      return () => {
        if (slot.contains(slot.ownerDocument.activeElement)) focusComposer(composerAccess);
      };
    },
    [composerAccess],
  );

  const showStop = root.running || root.status === "waiting" || stopping;
  const steering = root.running && hasInput;
  const sendEnabled = needsFolder ? ready : canSend && hasInput;
  const disabled = showStop ? !stop || !runtimeAvailable || stopping : !sendEnabled;
  const shortcut = bindings.find(
    (binding) =>
      binding.handler &&
      binding.description === (showStop ? "composer.key.stopDesc" : "composer.key.sendDesc"),
  )?.key;
  const label = showStop
    ? t(stopping ? "composer.action.stopping" : "composer.action.stop")
    : t(activeSessionId ? "composer.action.send" : "composer.folder.required");
  const cancel = () => {
    const restoreFocus = captureComposerFocus(composerAccess);
    if (stop?.()) restoreFocus();
  };
  const variant = steering ? "ghost" : showStop || sendEnabled ? "primary" : "tertiary";
  return (
    <div {...stylex.props(composerStyles.runActions)}>
      <div
        ref={steering ? releaseAction : undefined}
        inert={!steering}
        aria-hidden={!steering || undefined}
        {...stylex.props(composerStyles.steerSlot, steering && composerStyles.steerOpen)}
      >
        <div {...stylex.props(composerStyles.steerClip)}>
          <Button
            data-composer-steer={steering ? "" : undefined}
            focusableWhenDisabled
            disabled={!steering || !canSend}
            isPending={sending}
            aria-label={t("composer.action.steer")}
            aria-describedby={warningId}
            onClick={submit}
            variant="primary"
            size="md"
            {...stylex.props(composerStyles.cornerAction, composerStyles.steerAction)}
          >
            {!sending && <Icon name="arrow-up" size="composer" full />}
            {t("composer.action.steerShort")}
          </Button>
        </div>
      </div>
      {/* A press that starts on Stop must never land on Send when the turn ends. */}
      <div
        key={showStop ? "stop" : "send"}
        ref={releaseAction}
        {...stylex.props(composerStyles.runActions)}
      >
        <Tooltip.Button
          shortcut={
            !disabled && !needsFolder && shortcut
              ? formatForDisplay(normalizeHotkey(shortcut))
              : undefined
          }
          focusableWhenDisabled
          disabled={disabled}
          isPending={showStop ? stopping : sending}
          aria-label={label}
          aria-describedby={showStop ? undefined : warningId}
          aria-haspopup={!showStop && needsFolder ? "dialog" : undefined}
          onClick={showStop ? cancel : needsFolder ? () => directory.open() : submit}
          variant={variant}
          isIconOnly
          {...stylex.props(composerStyles.cornerAction)}
          size="md"
        >
          <motion.span
            style={{ display: "flex" }}
            initial={showStop ? { scale: 1.35, opacity: 0.5 } : { y: 3, scale: 0.8, opacity: 0.5 }}
            animate={{ y: 0, scale: 1, opacity: 1 }}
            transition={glyphSwapTransition}
          >
            <Icon
              name={showStop ? "stop" : needsFolder ? "folder-open" : "arrow-up"}
              size={showStop ? "composer" : "lg"}
              full
            />
          </motion.span>
        </Tooltip.Button>
      </div>
    </div>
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
