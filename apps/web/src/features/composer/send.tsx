import * as stylex from "@stylexjs/stylex";
import { useComposer } from "@/features/composer/public/composer";
import { use, useCallback } from "react";
import { motion } from "motion/react";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { shortcutLabel } from "@/features/command/public/shortcutOverrides";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { useMotion } from "@/lib/motion";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { Button, Tooltip } from "@flame/ui";
import { Icon } from "@/ui/index";
import {
  useCurrentRootMaterial,
  useIsRunOpening,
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
import {
  useActiveSessionId,
  useDraftOpening,
  useDraftPlace,
} from "@/features/agent/public/session";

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
  const opening = useIsRunOpening();
  const stopping = useRunCancellationPending(root.runId);
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const activeSessionId = useActiveSessionId();
  const place = useDraftPlace();
  const openingDraft = useDraftOpening() && !activeSessionId;
  const { agentCanSend, warningId } = use(ComposerCapabilities);
  const bindings = useExtensionPoint(COMPOSER_KEY_BINDING);
  const canSend =
    runtimeAvailable && attachmentsReady && !deliveryPending && !warningId && agentCanSend;
  const needsFolder = !activeSessionId && hasInput && place !== null && !place.folder;
  const sending = deliveryPending || readingImages || openingDraft;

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

  const showStop = opening || root.running || root.status === "waiting" || stopping;
  const steering = root.running && hasInput;
  const sendEnabled = canSend && hasInput;
  const disabled = showStop ? !opening && (!stop || !runtimeAvailable || stopping) : !sendEnabled;
  const shortcut = bindings.find(
    (binding) =>
      binding.handler &&
      binding.description === (showStop ? "composer.key.stopDesc" : "composer.key.sendDesc"),
  )?.key;
  const label = showStop
    ? t(stopping ? "composer.action.stopping" : "composer.action.stop")
    : t(needsFolder ? "composer.folder.required" : "composer.action.send");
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
          shortcut={!disabled && !needsFolder && shortcut ? shortcutLabel(shortcut) : undefined}
          focusableWhenDisabled
          disabled={disabled}
          // The Run is about to appear. Until then a double press must not stop it.
          aria-disabled={opening || undefined}
          isPending={showStop ? stopping : sending}
          aria-label={label}
          aria-describedby={showStop ? undefined : warningId}
          aria-haspopup={!showStop && needsFolder ? "dialog" : undefined}
          onClick={opening ? undefined : showStop ? cancel : submit}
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
