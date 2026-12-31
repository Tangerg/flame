import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { NoticeTray, ActivityText, Button, Tooltip, vocab } from "@flame/ui";
import { space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import { toolActionLabel, toolIntent } from "@/features/agent/public/messagePresentation";
import {
  resolvedWorkspaceCwd,
  useAcknowledgeEffects,
  useActiveSessionId,
  useActiveSessionWorkspace,
  useConversationKey,
  useUnknownOutcomes,
} from "@/features/agent/public/session";
import { useActiveHistoryId } from "@/features/agent/public/sessionMaterial";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useToolSource } from "@/features/plugins/public/tools";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";

const styles = stylex.create({
  review: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "center",
    columnGap: space.s3,
    paddingInline: space.s2,
    paddingBlock: space.s2,
  },
  title: {
    display: "flex",
    alignItems: "baseline",
    gap: space.s1_5,
    paddingInlineStart: space.s1,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
  mark: { alignSelf: "flex-start", marginTop: space.s0_5 },
  sources: {
    gridRow: 2,
    gridColumn: "1 / -1",
    margin: 0,
    paddingInlineStart: space.s4,
    listStyle: "none",
  },
  source: { width: "100%" },
  action: {
    display: "flex",
    alignItems: "center",
    flex: 1,
    minWidth: 0,
    gap: space.s1_5,
    textAlign: "start",
  },
  secondary: { maxWidth: "44%", flexShrink: 2 },
  confirm: { gridRow: 1, gridColumn: 2 },
});

const isClipped = (button: Element) =>
  [...button.querySelectorAll("span, bdi")].some((part) => part.scrollWidth > part.clientWidth);

/** Keep each action inspectable before acknowledging the whole list. */
export function UnknownOutcomesRow() {
  const t = useT();
  const sessionId = useActiveSessionId();
  const historyId = useActiveHistoryId();
  const outcomes = useUnknownOutcomes();
  const folder = resolvedWorkspaceCwd(useActiveSessionWorkspace());
  const openSource = useOpenReferenceSource();
  const toolSource = useToolSource();
  const composer = useComposer();

  return (
    <NoticeTray.Row
      key={useConversationKey()}
      shown={outcomes.length > 0 && historyId !== null}
      onFocusExit={() => composer.focus()}
    >
      <div data-slot="unknown-outcomes" {...stylex.props(styles.review, typeStep.uiSm)}>
        <div role="status" {...stylex.props(styles.title)}>
          <Icon
            name="alert"
            size="sm"
            className={stylex.props(styles.mark, vocab.hold, vocab.warning).className}
          />
          {t("unknownOutcomes.title", { count: outcomes.length })}
        </div>
        <ul {...stylex.props(styles.sources)}>
          {outcomes.map(({ effect, call, childRunId }) => {
            const { tool: source, title, target } = effect;
            const { label, detail } = call
              ? toolIntent(t, call, folder)
              : {
                  label: toolActionLabel(t, { name: source.name, title, source }, "action"),
                  detail: target ? { kind: "machine" as const, value: target } : undefined,
                };
            const origin = toolSource(source);
            const name = [origin, label.value, detail?.value].filter(Boolean).join(" ");
            return (
              <li key={effect.id}>
                <Tooltip canOpen={isClipped}>
                  <Button
                    variant="ghost"
                    tone="muted"
                    size="sm"
                    aria-label={name}
                    {...stylex.props(styles.source)}
                    onClick={({ currentTarget }) =>
                      void openSource(
                        { kind: "tool", sessionId, itemId: effect.id, childRunId },
                        currentTarget,
                      )
                    }
                  >
                    <span {...stylex.props(styles.action, typeStep.uiSm)}>
                      {origin && (
                        <bdi {...stylex.props(styles.secondary, vocab.truncate)}>{origin}</bdi>
                      )}
                      <ActivityText value={label} styles={detail ? styles.secondary : vocab.ink} />
                      {detail && <ActivityText value={detail} styles={vocab.ink} />}
                    </span>
                    <Icon
                      name="chevron-right"
                      size="xs"
                      className={stylex.props(vocab.hold).className}
                    />
                  </Button>
                  <Tooltip.Content placement="top start">
                    <span dir="auto" aria-hidden="true">
                      {name}
                    </span>
                  </Tooltip.Content>
                </Tooltip>
              </li>
            );
          })}
        </ul>
        {historyId && (
          <Acknowledge
            key={historyId}
            sessionId={sessionId}
            historyId={historyId}
            effectIds={outcomes.map(({ effect }) => effect.id)}
          />
        )}
      </div>
    </NoticeTray.Row>
  );
}

function Acknowledge({
  sessionId,
  historyId,
  effectIds,
}: {
  sessionId: string;
  historyId: string;
  effectIds: string[];
}) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const acknowledge = useAcknowledgeEffects();
  const available = useRuntimeCommandsAvailable();
  const [pending, setPending] = useState(false);

  const confirm = async (button: HTMLButtonElement) => {
    const page = button.ownerDocument;
    const focus = page.activeElement;
    setPending(true);
    try {
      const accepted = await acknowledge({ sessionId, historyId, effectIds });
      if (!accepted || agent.getActiveSessionId() !== sessionId) return;
      if (page.activeElement === focus) composer.focus();
    } finally {
      setPending(false);
    }
  };

  return (
    <Button
      size="sm"
      variant="outline"
      className={stylex.props(styles.confirm).className}
      disabled={!available}
      isPending={pending}
      onClick={({ currentTarget }) => void confirm(currentTarget)}
    >
      {t("unknownOutcomes.action.acknowledge")}
    </Button>
  );
}
