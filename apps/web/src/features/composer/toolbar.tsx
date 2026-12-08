import { useNotifications } from "@/features/notifications/public/notifier";
import { useComposer } from "@/features/composer/public/composer";
import { useAgent } from "@/features/agent/public/agent";
import { iconGlyph } from "@/ui/icons/index";
import { use, useId, useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { DropdownMenu } from "@/ui/index";
import { HiddenFileInput } from "@/ui/index";
import { Icon } from "@/ui/index";
import { Kbd } from "@/ui/index";
import { IconButton, vocab } from "@flame/ui";
import { type IconName } from "@/ui/icons/index";
import { space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { toolbarStyles } from "@/features/composer/toolbarStyles";
import { AgentComposerChip } from "@/ui/agent/index";
import { imageFiles } from "@/features/composer/adapters/imageFiles";
import { ComposerImageDelivery } from "@/features/composer/ui/composerImageDelivery";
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
import { useLocale, useT } from "@/lib/i18n/index";
import { definePlugin } from "@/extensions/definePlugin";
import { startComposerSlashCommand, useComposerText } from "@/features/composer/public/draft";
import { focusComposer } from "@/features/composer/public/focus";
import { ModelPicker } from "@/features/composer/ui/ModelPicker";
import { ReasoningEffortPill } from "@/features/composer/ui/ReasoningEffortPill";
import { useComposerChoicePopup } from "@/features/composer/ui/composerToolbarPopup";
import { runtimeName, useRuntime, useRuntimeGeneration } from "@/features/connection/public/runtime";

const addMenu = stylex.create({
  line: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s4,
    minWidth: 0,
  },
  notes: {
    display: "grid",
    rowGap: space.s1,
    paddingBlock: space.s1,
    paddingInline: space.s2,
    maxWidth: "30ch",
  },
});

const styles = stylex.create({
  inputOptions: {
    display: "flex",
    minWidth: 0,
    // Wrap secondary controls when the model name needs its preferred width.
    flex: { default: null, "@container composer (width < 480px)": "1 1 auto" },
    maxWidth: { default: "100%", "@container composer (width < 480px)": "max-content" },
    alignItems: { default: "center", "@container composer (width < 480px)": "flex-end" },
    gap: { default: space.s1_5, "@container composer (width < 480px)": space.s1 },
  },
  modelOptions: {
    display: "flex",
    minWidth: 0,
    alignItems: { default: "center", "@container composer (width < 480px)": "flex-end" },
    gap: space.s0_5,
    paddingInlineEnd: { default: space.s1, "@container composer (width < 480px)": 0 },
  },
  scope: {
    marginTop: space.s1,
    maxWidth: "36ch",
    fontWeight: weight.regular,
  },
  sessionMode: {
    display: "block",
    marginTop: space.s1_5,
  },
});

function ModelOptions() {
  const t = useT();
  return (
    <div
      role="group"
      aria-label={t("composer.modelOptions")}
      {...stylex.props(styles.modelOptions)}
    >
      <ModelPicker />
      <ReasoningEffortPill />
    </div>
  );
}

function InputOptions() {
  return (
    <div {...stylex.props(styles.inputOptions)}>
      <AddToMessageMenu />
      <ModelOptions />
    </div>
  );
}

function AddToMessageMenu() {
  const composerAccess = useComposer();

  const t = useT();
  const addImageFiles = composerAccess.useAddImageFiles();
  const inputRef = useRef<HTMLInputElement>(null);
  const imageNoteId = useId();
  const commandNoteId = useId();
  const { acceptsImages: canAttach } = use(ComposerImageDelivery);
  const value = useComposerText();
  const canStartCommand = value.trim() === "";
  const finishInsertion = useRef<((currentValue: string) => boolean) | null>(null);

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
      <DropdownMenu.Root
        onOpenChange={(open) => {
          if (open) finishInsertion.current = null;
        }}
      >
        <DropdownMenu.Trigger
          render={
            <IconButton
              icon={iconGlyph("plus")}
              iconSize={16}
              aria-label={t("composer.add")}
              tooltipSide="inline-start"
              styles={composerStyles.cornerAction}
            />
          }
        />
        <DropdownMenu.Content
          side="bottom"
          align="start"
          sideOffset={8}
          finalFocus={() => {
            const finish = finishInsertion.current;
            finishInsertion.current = null;
            return finish?.(value) ?? true;
          }}
        >
          <DropdownMenu.Item
            layout="glyph"
            disabled={!canAttach}
            aria-describedby={canAttach ? undefined : imageNoteId}
            onClick={() => inputRef.current?.click()}
          >
            <Icon name="image" size="md" />
            <span {...stylex.props(vocab.truncate)}>{t("composer.attachImage")}</span>
          </DropdownMenu.Item>
          <DropdownMenu.Item
            layout="glyph"
            onClick={() => {
              const insert = composerAccess.captureFileReferenceInsertion();
              finishInsertion.current = insert && (() => !insert());
            }}
          >
            <Icon name="file-text" size="md" />
            <span {...stylex.props(addMenu.line)}>
              <span {...stylex.props(vocab.truncate)}>{t("composer.add.file")}</span>
              <Kbd variant="inline" aria-hidden="true">
                @
              </Kbd>
            </span>
          </DropdownMenu.Item>
          <DropdownMenu.Item
            layout="glyph"
            disabled={!canStartCommand}
            aria-describedby={canStartCommand ? undefined : commandNoteId}
            onClick={() => {
              const inserted = startComposerSlashCommand(composerAccess);
              finishInsertion.current = (currentValue) => {
                if (currentValue === inserted) focusComposer(composerAccess);
                return false;
              };
            }}
          >
            <Icon name="command" size="md" />
            <span {...stylex.props(addMenu.line)}>
              <span {...stylex.props(vocab.truncate)}>{t("composer.add.command")}</span>
              <Kbd variant="inline" aria-hidden="true">
                /
              </Kbd>
            </span>
          </DropdownMenu.Item>
          {(!canAttach || !canStartCommand) && (
            <div {...stylex.props(addMenu.notes, typeStep.uiSm)}>
              {!canAttach && (
                <div id={imageNoteId} {...stylex.props(toolbarStyles.optionDetail)}>
                  {t("composer.attachImage.unsupported")}
                </div>
              )}
              {!canStartCommand && (
                <div id={commandNoteId} {...stylex.props(toolbarStyles.optionDetail)}>
                  {t("composer.add.command.startsMessage")}
                </div>
              )}
            </div>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Root>
    </>
  );
}

const MODE_ICON: Record<ApprovalMode, IconName> = {
  safe: "shield",
  balanced: "gauge",
  yolo: "alert",
};

function ApprovalModePill() {
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const runtime = useRuntime();
  const generation = useRuntimeGeneration();

  const t = useT();
  const locale = useLocale();
  const popup = useComposerChoicePopup();
  const titleId = useId();
  const scopeId = useId();
  const sessionModeId = useId();
  const sessionId = useActiveSessionId();
  const { data: approval, isError } = useApprovalMode(generation ?? undefined);
  const sessionApproval = useSessionApprovalMode(generation && sessionId ? { generation, sessionId } : undefined);
  if (!generation || isError || approval === undefined) return null;
  const { mode, modes } = approval;
  const scope = t("approvals.mode.scope", { runtime: runtimeName(runtime, generation) ?? generation.endpoint });
  const sessionMode = sessionApproval.isSuccess ? sessionApproval.data.mode : undefined;
  const sessionModeLabel =
    sessionMode === undefined
      ? t(sessionApproval.isError ? "approvals.mode.unavailable" : "common.loading")
      : t(sessionMode === "plan" ? "approvals.mode.plan" : APPROVAL_MODE_LABEL_KEY[sessionMode]);
  const full = mode === "yolo";
  const onSelect = async (next: ApprovalMode) => {
    if (runtime.connection.connectionGeneration() !== generation) return;
    const resumeDraft = popup.captureDraftResume();
    try {
      if (next !== mode) {
        const result = await agentAccess.setApprovalMode(next);
        messages.notify(
          "info",
          t("approvals.mode.changed", { mode: t(APPROVAL_MODE_LABEL_KEY[result.mode]) }),
          { description: scope, source: "approvals" },
        );
      }
      resumeDraft();
    } catch (err) {
      messages.notify("error", rpcErrorText(err) ?? t("approvals.error.mode"));
    }
  };
  return (
    <DropdownMenu.Root onOpenChange={popup.onOpenChange}>
      <DropdownMenu.Trigger
        render={
          <AgentComposerChip
            ref={popup.triggerRef}
            type="button"
            actionLabel={t("composer.changeApprovalDefault")}
            variant={full ? "wash" : "ghost"}
            tone={full ? "warning" : undefined}
            leading={<Icon name={MODE_ICON[mode]} size="composer" full />}
            label={t("composer.approvalDefault", { mode: t(APPROVAL_MODE_LABEL_KEY[mode]) })}
            shrink="gives"
          />
        }
      />
      <DropdownMenu.Content
        ref={popup.popupRef}
        finalFocus={popup.finalFocus}
        side="bottom"
        align="start"
        sideOffset={8}
        aria-labelledby={titleId}
        aria-describedby={sessionId ? `${scopeId} ${sessionModeId}` : scopeId}
      >
        <div {...stylex.props(toolbarStyles.menuHeading, typeStep.uiSm)}>
          <span id={titleId}>{t("approvals.mode")}</span>
          <span id={scopeId} {...stylex.props(toolbarStyles.optionDetail, styles.scope)}>
            {scope}
          </span>
          {sessionId && (
            <span id={sessionModeId} role="status" {...stylex.props(styles.sessionMode)}>
              {t("approvals.mode.currentSession", { mode: sessionModeLabel })}
            </span>
          )}
        </div>
        <DropdownMenu.RadioGroup
          value={mode}
          onValueChange={(next) => {
            const policy = modes.find((policy) => policy.mode === next);
            if (policy) void onSelect(policy.mode);
          }}
        >
          {modes.map((policy) => {
            const label = t(APPROVAL_MODE_LABEL_KEY[policy.mode]);
            return (
              <DropdownMenu.RadioItem
                key={policy.mode}
                value={policy.mode}
                label={label}
                layout="pick"
                styles={toolbarStyles.describedRow}
              >
                <span {...stylex.props(toolbarStyles.optionGlyphBox)}>
                  <Icon
                    name={MODE_ICON[policy.mode]}
                    size="md"
                    className={stylex.props(toolbarStyles.optionGlyph).className}
                  />
                </span>
                <span {...stylex.props(vocab.min)}>
                  <span {...stylex.props(toolbarStyles.optionTitle, typeStep.uiMd)}>
                    {label}
                  </span>
                  <span {...stylex.props(toolbarStyles.optionDetail, typeStep.uiSm)}>
                    {describeApprovalMode(policy, t, locale)}
                  </span>
                </span>
                <DropdownMenu.RadioItemIndicator>
                  <span {...stylex.props(toolbarStyles.optionGlyphBox)}>
                    <Icon name="check" size="xs" className={stylex.props(vocab.accent).className} />
                  </span>
                </DropdownMenu.RadioItemIndicator>
              </DropdownMenu.RadioItem>
            );
          })}
        </DropdownMenu.RadioGroup>
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  );
}

export const composerToolbar = definePlugin({
  name: "flame.builtin.composer-toolbar",
  setup(ctx) {
    contributeLayout(ctx.contributions, "composer.toolbar.start", {
      id: "input-options",
      order: 0,
      component: InputOptions,
    });
    contributeLayout(ctx.contributions, "composer.toolbar.start", {
      id: "approval",
      order: 3,
      component: ApprovalModePill,
    });
  },
});
