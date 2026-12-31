import { useNotifications } from "@/features/notifications/public/notifier";
import { useComposer } from "@/features/composer/public/composer";
import { useAgent } from "@/features/agent/public/agent";
import { use } from "react";
import * as stylex from "@stylexjs/stylex";
import { InsertMenu, ModeMenu } from "@flame/ui";
import { iconGlyph, type IconName } from "@/ui/icons/index";
import { imageFiles } from "@/features/composer/adapters/imageFiles";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { StarterItems } from "./starters";
import {
  APPROVAL_MODE_LABEL_KEY,
  describeApprovalMode,
  useApprovalMode,
  useSessionApprovalMode,
  type ApprovalMode,
} from "@/features/agent/public/approvalPolicy";
import { useActiveSessionId } from "@/features/agent/public/session";
import { rpcErrorText } from "@/lib/rpcErrors";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { definePlugin } from "@/extensions/definePlugin";
import { useComposerText } from "@/features/composer/public/draft";
import { ModelPicker } from "@/features/composer/ui/ModelPicker";
import { useComposerChoiceOrigin } from "@/features/composer/ui/choiceOrigin";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";

const styles = stylex.create({
  permission: { maxWidth: "min(50cqi, 16rem)" },
});

function AddToMessageMenu() {
  const composer = useComposer();
  const intake = composer.useImageIntake();
  const t = useT();
  const { acceptsImages, offerStarters } = use(ComposerCapabilities);
  const hasInput = composer.useHasInput();
  const value = useComposerText();
  return (
    <InsertMenu
      label={t("composer.add")}
      origin={useComposerChoiceOrigin()}
      files={{
        label: t("composer.attachImage"),
        icon: iconGlyph("image"),
        accept: "image/*",
        multiple: true,
        unavailable: acceptsImages ? undefined : t("composer.attachImage.unsupported"),
        onFiles(selected) {
          const images = imageFiles(selected);
          if (images.length) intake.addFiles(images);
        },
      }}
    >
      <InsertMenu.Item
        label={t("composer.add.file")}
        icon={iconGlyph("file-search")}
        shortcut="@"
        capture={() => composer.captureInsertion({ kind: "file" })}
      />
      <InsertMenu.Item
        label={t("composer.add.command")}
        icon={iconGlyph("command")}
        shortcut="/"
        unavailable={value.trim() ? t("composer.add.command.startsMessage") : undefined}
        capture={() => composer.captureInsertion({ kind: "command" })}
      />
      {offerStarters && !hasInput && <StarterItems />}
    </InsertMenu>
  );
}

const MODE_ICON: Record<ApprovalMode, IconName> = {
  safe: "shield-lock",
  balanced: "shield",
  auto: "shield-check",
  yolo: "shield-alert",
};

function ApprovalMenu() {
  const origin = useComposerChoiceOrigin();
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const runtime = useRuntime();
  const t = useT();
  const sessionId = useActiveSessionId();
  const { data: approval, isPending } = useApprovalMode();
  const sessionApproval = useSessionApprovalMode(sessionId || undefined);
  useStartupHold(isPending || (sessionId !== "" && sessionApproval.isPending));
  if (approval === undefined) return null;
  const { mode, allowed, version } = approval;
  const scope = t("approvals.mode.scope");
  const effectiveMode = sessionApproval.isSuccess ? sessionApproval.data : undefined;
  // New turns follow the default, so it also stands in while a Session's own mode is being read.
  const effective = effectiveMode?.base ?? (sessionApproval.isError ? undefined : mode);
  const readOnly = !!effectiveMode?.planOnly;
  const label = readOnly
    ? t("approvals.mode.readOnly")
    : t(effective ? APPROVAL_MODE_LABEL_KEY[effective] : "approvals.mode.unavailable");
  const tooltip = t(sessionId ? "approvals.mode.currentSession" : "composer.approvalDefault", {
    mode: label,
  });
  const icon = readOnly ? "shield-lock" : effective ? MODE_ICON[effective] : "shield";
  return (
    <ModeMenu
      label={t("approvals.mode.allSessions")}
      origin={origin}
      value={mode}
      trigger={{
        label,
        hint: tooltip,
        icon: iconGlyph(icon),
        actionLabel: t("composer.changeApprovalDefault"),
        warning: !readOnly && effective === "yolo",
        ...stylex.props(styles.permission),
      }}
      options={allowed.map((option) => ({
        value: option,
        label: t(APPROVAL_MODE_LABEL_KEY[option]),
        icon: iconGlyph(MODE_ICON[option]),
        description: describeApprovalMode(option, t),
      }))}
      onApply={async (next) => {
        if (!runtimeCommandsAvailable(runtime) || next === mode) return;
        try {
          const result = await agentAccess.setApprovalMode({ mode: next, version });
          const message = t("approvals.mode.changed", {
            mode: t(APPROVAL_MODE_LABEL_KEY[result.mode]),
          });
          messages.record({
            plugin: "approvals",
            level: "info",
            message,
            description: scope,
            read: true,
          });
          return message;
        } catch (error) {
          messages.notify("error", rpcErrorText(t, error) ?? t("approvals.error.mode"));
        }
      }}
    />
  );
}

export const composerToolbar = definePlugin({
  name: "flame.builtin.composer-toolbar",
  setup(ctx) {
    contributeLayout(ctx.contributions, "composer.toolbar.start", {
      id: "add",
      order: 0,
      component: AddToMessageMenu,
    });
    contributeLayout(ctx.contributions, "composer.toolbar.start", {
      id: "approval",
      order: 1,
      component: ApprovalMenu,
    });
    contributeLayout(ctx.contributions, "composer.toolbar.end", {
      id: "model",
      order: 70,
      component: ModelPicker,
    });
  },
});
