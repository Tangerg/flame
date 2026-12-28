import { useNotifications } from "@/features/notifications/public/notifier";
import { useComposer } from "@/features/composer/public/composer";
import { useAgent } from "@/features/agent/public/agent";
import { use, useId, useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { HiddenFileInput } from "@/ui/index";
import { Icon } from "@/ui/index";
import { vocab, Dropdown, ModeMenu, Tooltip, useChoiceFocus } from "@flame/ui";
import { iconGlyph, type IconName } from "@/ui/icons/index";
import { color, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { imageFiles } from "@/features/composer/adapters/imageFiles";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { StarterItems } from "@/features/composer/starters";
import { composerStyles } from "@/features/composer/ui/composerStyles";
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
import { definePlugin } from "@/extensions/definePlugin";
import { useComposerText } from "@/features/composer/public/draft";
import { ModelPicker } from "@/features/composer/ui/ModelPicker";
import { useComposerChoiceOrigin } from "@/features/composer/ui/choiceOrigin";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";

const addMenu = stylex.create({
  // The menu returns focus to the editor on unmount. An animated exit can swallow the next keys.
  popup: {
    animationName: { default: null, ":is([data-ending-style])": "none" },
  },
  note: { display: "block", lineHeight: leading.snug, color: color.muted },
  notes: {
    display: "grid",
    rowGap: space.s1,
    paddingBlock: space.s1,
    paddingInline: space.s2,
    maxWidth: "30ch",
  },
});

const styles = stylex.create({
  permission: { maxWidth: "min(32cqi, 16rem)" },
});

function AddToMessageMenu() {
  const composerAccess = useComposer();
  const popup = useChoiceFocus(useComposerChoiceOrigin());
  const t = useT();
  const addImageFiles = composerAccess.useAddImageFiles();
  const inputRef = useRef<HTMLInputElement>(null);
  const imageNoteId = useId();
  const commandNoteId = useId();
  const { acceptsImages: canAttach, offerStarters } = use(ComposerCapabilities);
  const hasInput = composerAccess.useHasInput();
  const value = useComposerText();
  const canStartCommand = value.trim() === "";
  const finishInsertion = useRef<(() => boolean) | null>(null);
  const startCommand = (command?: string) => {
    finishInsertion.current = composerAccess.captureInsertion({ kind: "command", command });
  };

  return (
    <>
      <HiddenFileInput
        ref={inputRef}
        accept="image/*"
        multiple
        aria-label={t("composer.attachImage")}
        onChange={(e) => {
          const files = imageFiles(e.target.files);
          e.target.value = "";
          if (files.length > 0) addImageFiles(files);
        }}
      />
      <Dropdown
        onOpenChange={(open) => {
          popup.onOpenChange(open);
          if (open) finishInsertion.current = null;
        }}
      >
        <Tooltip.Button
          {...popup.trigger}
          aria-label={t("composer.add")}
          variant="ghost"
          isIconOnly
          {...stylex.props(composerStyles.cornerAction, vocab.hold)}
          size="md"
        >
          <Icon name="plus" size="lg" full />
        </Tooltip.Button>
        <Dropdown.Popover
          ref={popup.popupRef}
          placement="top start"
          {...stylex.props(addMenu.popup)}
          finalFocus={() => {
            const finish = finishInsertion.current;
            finishInsertion.current = null;
            return finish ? !finish() : popup.finalFocus();
          }}
        >
          <Dropdown.Menu>
            <Dropdown.Item
              disabled={!canAttach}
              aria-describedby={canAttach ? undefined : imageNoteId}
              onClick={() => inputRef.current?.click()}
            >
              <Icon name="image" size="md" />
              <span {...stylex.props(vocab.truncate)}>{t("composer.attachImage")}</span>
            </Dropdown.Item>
            <Dropdown.Item
              shortcut="@"
              onClick={() => {
                finishInsertion.current = composerAccess.captureInsertion({ kind: "file" });
              }}
            >
              <Icon name="file-search" size="md" />
              <span {...stylex.props(vocab.truncate)}>{t("composer.add.file")}</span>
            </Dropdown.Item>
            <Dropdown.Item
              shortcut="/"
              disabled={!canStartCommand}
              aria-describedby={canStartCommand ? undefined : commandNoteId}
              onClick={() => startCommand()}
            >
              <Icon name="command" size="md" />
              <span {...stylex.props(vocab.truncate)}>{t("composer.add.command")}</span>
            </Dropdown.Item>
            {(!canAttach || !canStartCommand) && (
              <div {...stylex.props(addMenu.notes, typeStep.uiSm)}>
                {!canAttach && (
                  <div id={imageNoteId} {...stylex.props(addMenu.note)}>
                    {t("composer.attachImage.unsupported")}
                  </div>
                )}
                {!canStartCommand && (
                  <div id={commandNoteId} {...stylex.props(addMenu.note)}>
                    {t("composer.add.command.startsMessage")}
                  </div>
                )}
              </div>
            )}
            {offerStarters && !hasInput && (
              <StarterItems
                onCommand={startCommand}
                onReference={(prompt) => {
                  finishInsertion.current = composerAccess.captureInsertion({
                    kind: "reference",
                    prefix: prompt,
                  });
                }}
              />
            )}
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
    </>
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
  const { data: approval } = useApprovalMode();
  const sessionApproval = useSessionApprovalMode(sessionId || undefined);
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
        } catch (err) {
          messages.notify("error", rpcErrorText(err) ?? t("approvals.error.mode"));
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
