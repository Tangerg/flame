import { FolderOpen } from "@flame/icons/react";
import { useComposer } from "@/features/composer/public/composer";
import { use } from "react";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { DraftActions, shortcutLabel } from "@flame/ui";
import {
  useCurrentRootMaterial,
  useIsRunOpening,
  useRunCancellationPending,
  useStopCurrentRootRun,
} from "@/features/agent/public/run";
import { useRequestInTurn, type WordsUse } from "@/features/agent/public/hitl";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { captureComposerFocus, focusComposer } from "@/features/composer/public/focus";
import { useSubmitComposer } from "@/features/composer/ui/useSubmitComposer";
import {
  useRuntimeAway,
  useRuntimeCommandsAvailable,
} from "@/features/connection/public/serviceStatus";
import {
  useActiveSessionId,
  useDraftOpening,
  useDraftPlace,
} from "@/features/agent/public/session";

const ANSWERS = {
  answer: "question.action.answer",
  changes: "plan.review.revise",
} as const satisfies Record<WordsUse, string>;

function SendButton() {
  const composerAccess = useComposer();

  const t = useT();
  const hasInput = composerAccess.useHasInput();
  const held = composerAccess.useSendHeld();
  const submit = useSubmitComposer();
  const deliveryPending = composerAccess.useInputDeliveryPending();
  const stop = useStopCurrentRootRun();
  const root = useCurrentRootMaterial();
  const away = useRuntimeAway();
  // Out of reach there is nothing to stop, and the next message can already be sent off.
  const opening = useIsRunOpening() && !away;
  const stopping = useRunCancellationPending(root.runId);
  const activeSessionId = useActiveSessionId();
  const place = useDraftPlace();
  const openingDraft = useDraftOpening() && !activeSessionId;
  const { readiness, warningId, waiting, wordsUse } = use(ComposerCapabilities);
  const bindings = useExtensionPoint(COMPOSER_KEY_BINDING);
  const { request } = useRequestInTurn();
  const reachable = useRuntimeCommandsAvailable();
  // A message can wait until the Runtime is back, an answer cannot.
  const canSend = wordsUse ? reachable : readiness !== "refused";
  const needsFolder = !activeSessionId && hasInput && place !== null && !place.folder;
  // What is sent now goes out once the work has come to its end or to its answer.
  const queues = waiting || (root.running && root.compacts);
  const sending = deliveryPending || (held && !queues) || openingDraft;

  const showStop = opening || root.running || root.status === "waiting" || stopping;
  const steering = root.running && !queues && !stopping && hasInput;
  const shortcut = bindings.find(
    (binding) =>
      binding.handler &&
      binding.description === (showStop ? "composer.key.stopDesc" : "composer.key.sendDesc"),
  )?.key;
  const cancel = () => {
    const restoreFocus = captureComposerFocus(composerAccess);
    if (stop?.()) restoreFocus();
  };
  // Escape answers an approval, or takes a message back, before it stops the work.
  const isKeyTaken = showStop && (request?.kind === "approval" || held);
  const keys = shortcut && !isKeyTaken ? shortcutLabel(shortcut) : undefined;
  return (
    <DraftActions
      focusableWhenDisabled
      onFocusExit={() => focusComposer(composerAccess)}
      send={{
        label: t(needsFolder ? "composer.folder.required" : "composer.action.send"),
        shortcut: keys,
        disabled: !canSend || !hasInput,
        descriptionId: warningId,
        isPending: sending,
        dialogIcon: needsFolder ? FolderOpen : undefined,
        onClick: queues && held ? composerAccess.takeBackSend : submit,
      }}
      stop={
        showStop
          ? {
              label: t(stopping ? "composer.action.stopping" : "composer.action.stop"),
              shortcut: keys,
              // There is no Run to stop yet, and a second press was not meant for it.
              disabled: !stop && !opening,
              isPending: stopping,
              // The answer is what the work waits for.
              isAside: !!request && !stopping,
              onClick: cancel,
              followUp: steering
                ? {
                    label: t("composer.action.steer"),
                    shortLabel: t("composer.action.steerShort"),
                  }
                : queues && hasInput
                  ? wordsUse
                    ? { label: t(ANSWERS[wordsUse]) }
                    : {
                        label: t(
                          waiting
                            ? "composer.action.sendAfterAnswer"
                            : "composer.action.sendAfterCompaction",
                        ),
                        isQueued: held,
                      }
                  : undefined,
            }
          : undefined
      }
    />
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
