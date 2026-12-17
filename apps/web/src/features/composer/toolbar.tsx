import { useNotifications } from "@/features/notifications/public/notifier";
import { useComposer } from "@/features/composer/public/composer";
import { useAgent } from "@/features/agent/public/agent";
import { use, useEffect, useId, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { HiddenFileInput } from "@/ui/index";
import { Icon } from "@/ui/index";
import { Kbd } from "@/ui/index";
import { vocab, Dropdown, Spinner, Tooltip } from "@flame/ui";
import { type IconName } from "@/ui/icons/index";
import { color, motion, space, surface, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { toolbarStyles } from "@/features/composer/toolbarStyles";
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
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { rpcErrorText } from "@/lib/rpcErrors";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { useLocale, useT } from "@/lib/i18n/index";
import { definePlugin } from "@/extensions/definePlugin";
import { useComposerText } from "@/features/composer/public/draft";
import { ModelPicker } from "@/features/composer/ui/ModelPicker";
import { useComposerChoicePopup } from "@/features/composer/ui/composerToolbarPopup";
import { useRuntime, useRuntimeGeneration } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";

const addMenu = stylex.create({
  // The menu returns focus to the editor on unmount. An animated exit can swallow the next keys.
  popup: {
    animationName: { default: null, ":is([data-ending-style])": "none" },
  },
  line: {
    display: "flex",
    flex: 1,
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
  permission: {
    minWidth: 0,
    maxWidth: "min(32cqi, 16rem)",
    gap: space.s1_5,
    paddingInline: space.s2,
    paddingBlock: 0,
    "--button-fg": color.muted,
  },
  fullAccess: {
    "--button-fg": color.warningSoftForeground,
    "--button-bg-hover": surface.warningSoft,
    "--button-bg-pressed": surface.warningSoft,
  },
  modeGlyph: { display: "grid", placeItems: "center", flexShrink: 0 },
  glyph: {
    display: "flex",
    gridArea: "1 / 1",
    transitionProperty: "opacity, scale",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  hiddenGlyph: { opacity: 0, scale: 0.75 },
  optionText: {
    maxWidth: "42ch",
    whiteSpace: "normal",
    overflowWrap: "anywhere",
  },
  scope: {
    marginTop: space.s1,
    maxWidth: "44ch",
    fontWeight: weight.regular,
  },
});

function AddToMessageMenu() {
  const composerAccess = useComposer();
  const popup = useComposerChoicePopup();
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
          anchor={popup.anchor}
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
              onClick={() => {
                finishInsertion.current = composerAccess.captureInsertion({ kind: "file" });
              }}
            >
              <Icon name="file-text" size="md" />
              <span {...stylex.props(addMenu.line)}>
                <span {...stylex.props(vocab.truncate)}>{t("composer.add.file")}</span>
                <Kbd variant="inline" aria-hidden="true">
                  @
                </Kbd>
              </span>
            </Dropdown.Item>
            <Dropdown.Item
              disabled={!canStartCommand}
              aria-describedby={canStartCommand ? undefined : commandNoteId}
              onClick={() => startCommand()}
            >
              <Icon name="command" size="md" />
              <span {...stylex.props(addMenu.line)}>
                <span {...stylex.props(vocab.truncate)}>{t("composer.add.command")}</span>
                <Kbd variant="inline" aria-hidden="true">
                  /
                </Kbd>
              </span>
            </Dropdown.Item>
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
  safe: "shield",
  balanced: "gauge",
  auto: "sparkle",
  yolo: "alert",
};

function ApprovalMenu() {
  const popup = useComposerChoicePopup();
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const runtime = useRuntime();
  const generation = useRuntimeGeneration();

  const t = useT();
  const locale = useLocale();
  const [applying, setApplying] = useState(false);
  const [receipt, setReceipt] = useState("");
  useEffect(() => {
    if (!receipt) return;
    const timer = window.setTimeout(() => setReceipt(""), 1400);
    return () => window.clearTimeout(timer);
  }, [receipt]);
  const titleId = useId();
  const scopeId = useId();
  const sessionModeId = useId();
  const supportsPlan = useRuntimeCapability("plan");
  const root = useCurrentRootMaterial();
  const sessionId = useActiveSessionId();
  const { data: approval, isError } = useApprovalMode(generation ?? undefined);
  const sessionApproval = useSessionApprovalMode(
    generation && sessionId ? { generation, sessionId } : undefined,
  );
  if (!generation || isError || approval === undefined) return null;
  const { mode, modes } = approval;
  const scope = t("approvals.mode.scope", {
    runtime: runtimeLocationLabel(runtime, generation, t),
  });
  const sessionMode = sessionApproval.isSuccess ? sessionApproval.data.mode : undefined;
  const sessionModeLabel =
    sessionMode === undefined
      ? t(sessionApproval.isError ? "approvals.mode.unavailable" : "common.loading")
      : t(sessionMode === "plan" ? "approvals.mode.plan" : APPROVAL_MODE_LABEL_KEY[sessionMode]);
  const planning = sessionMode === "plan";
  const busy = root.running || root.status === "waiting";
  const planAction = t(planning ? "approvals.plan.leave" : "approvals.plan.enter");
  const modeLabel = t(APPROVAL_MODE_LABEL_KEY[mode]);
  const effective = sessionId ? sessionMode : mode;
  const label = sessionId ? sessionModeLabel : modeLabel;
  const tooltip = sessionId
    ? t("approvals.mode.currentSession", { mode: label })
    : t("composer.approvalDefault", { mode: label });
  const icon = effective === "plan" ? "list-checks" : effective ? MODE_ICON[effective] : "shield";
  const confirm = (message: string, description?: string) => {
    // The button confirms the change. A toast here could cover the next approval.
    messages.record({ plugin: "approvals", level: "info", message, description, read: true });
    setReceipt(message);
  };
  const onSelect = async (next: ApprovalMode | "plan") => {
    if (applying || runtime.connection.connectionGeneration() !== generation) return;
    if (next === "plan" && (!sessionMode || busy || agentAccess.getActiveSessionId() !== sessionId))
      return;
    const resumeDraft = popup.captureDraftResume();
    setReceipt("");
    setApplying(true);
    try {
      if (next === "plan") {
        await agentAccess.setPlanMode(sessionId, !planning);
        if (agentAccess.getActiveSessionId() !== sessionId) return;
        confirm(t(planning ? "approvals.plan.left" : "approvals.plan.entered"));
      } else if (next !== mode) {
        const result = await agentAccess.setApprovalMode(next);
        confirm(
          t("approvals.mode.changed", { mode: t(APPROVAL_MODE_LABEL_KEY[result.mode]) }),
          scope,
        );
      }
      resumeDraft();
    } catch (err) {
      messages.notify("error", rpcErrorText(err) ?? t("approvals.error.mode"));
    } finally {
      setApplying(false);
    }
  };
  const choices = (
    <Dropdown.Popover
      placement="top start"
      anchor={popup.anchor}
      ref={popup.popupRef}
      finalFocus={popup.finalFocus}
      aria-labelledby={sessionId ? `${sessionModeId} ${titleId}` : titleId}
      aria-describedby={scopeId}
    >
      <Dropdown.Menu>
        {sessionId && (
          <div
            id={sessionModeId}
            role="status"
            {...stylex.props(toolbarStyles.menuHeading, typeStep.uiSm)}
          >
            {t("approvals.mode.currentSession", { mode: sessionModeLabel })}
          </div>
        )}
        {sessionId && supportsPlan && (
          <Dropdown.Item
            {...stylex.props(toolbarStyles.describedRow)}
            textValue={planAction}
            disabled={applying || !sessionMode || busy}
            onClick={() => void onSelect("plan")}
          >
            <span {...stylex.props(toolbarStyles.optionGlyphBox, typeStep.uiMd)}>
              <Icon name="list-checks" size="md" />
            </span>
            <span {...stylex.props(vocab.min, styles.optionText)}>
              <span {...stylex.props(toolbarStyles.optionTitle, typeStep.uiMd)}>{planAction}</span>
              <span {...stylex.props(toolbarStyles.optionDetail, typeStep.uiSm)}>
                {busy
                  ? t("approvals.plan.busy")
                  : planning
                    ? t("approvals.plan.leave.detail", { mode: modeLabel })
                    : t("approvals.plan.enter.detail")}
              </span>
            </span>
          </Dropdown.Item>
        )}
        <div {...stylex.props(toolbarStyles.menuHeading, typeStep.uiSm)}>
          <span id={titleId}>{t("approvals.mode")}</span>
          <span id={scopeId} {...stylex.props(toolbarStyles.optionDetail, styles.scope)}>
            {scope}
          </span>
        </div>
        <Dropdown.Section
          selectionMode="single"
          selectedKeys={[mode]}
          onSelectionChange={([next]) => {
            const policy = modes.find((policy) => policy.mode === next);
            if (policy) void onSelect(policy.mode);
          }}
        >
          {modes.map((policy) => {
            const label = t(APPROVAL_MODE_LABEL_KEY[policy.mode]);
            return (
              <Dropdown.Item
                {...stylex.props(toolbarStyles.describedRow)}
                id={policy.mode}
                textValue={label}
                key={policy.mode}
                disabled={applying}
              >
                <span {...stylex.props(toolbarStyles.optionGlyphBox, typeStep.uiMd)}>
                  <Icon
                    name={MODE_ICON[policy.mode]}
                    size="md"
                    className={stylex.props(toolbarStyles.optionGlyph).className}
                  />
                </span>
                <span {...stylex.props(vocab.min, styles.optionText)}>
                  <span {...stylex.props(toolbarStyles.optionTitle, typeStep.uiMd)}>{label}</span>
                  <span {...stylex.props(toolbarStyles.optionDetail, typeStep.uiSm)}>
                    {describeApprovalMode(policy, t, locale)}
                  </span>
                  {policy.mode === "auto" && (
                    <span {...stylex.props(toolbarStyles.optionDetail, typeStep.uiSm)}>
                      {t("approvals.mode.auto.detail")}
                    </span>
                  )}
                </span>
                <Dropdown.ItemIndicator {...stylex.props(toolbarStyles.check, typeStep.uiMd)} />
              </Dropdown.Item>
            );
          })}
        </Dropdown.Section>
      </Dropdown.Menu>
    </Dropdown.Popover>
  );
  const loading = effective === undefined && !sessionApproval.isError;
  return (
    <Dropdown onOpenChange={popup.onOpenChange}>
      <Tooltip.Button
        {...popup.trigger}
        type="button"
        aria-label={`${label}, ${t("composer.changeApprovalDefault")}`}
        hint={receipt || tooltip}
        aria-busy={applying || loading}
        variant="ghost"
        size="md"
        isIconOnly={loading}
        {...stylex.props(styles.permission, effective === "yolo" && styles.fullAccess)}
      >
        <span {...stylex.props(styles.modeGlyph)}>
          <span
            {...stylex.props(
              styles.glyph,
              (loading || applying || !!receipt) && styles.hiddenGlyph,
            )}
          >
            <Icon name={icon} size="composer" full />
          </span>
          <span {...stylex.props(styles.glyph, !receipt && styles.hiddenGlyph)}>
            <Icon name="check" size="composer" full />
          </span>
          {(loading || applying) && (
            <span {...stylex.props(styles.glyph)}>
              <Spinner color="current" size="sm" />
            </span>
          )}
        </span>
        {!loading && (
          <span data-slot="permission-label" {...stylex.props(vocab.truncate)}>
            {label}
          </span>
        )}
      </Tooltip.Button>
      <span role="status" className="sr-only">
        {receipt}
      </span>
      {choices}
    </Dropdown>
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
