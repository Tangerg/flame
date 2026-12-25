import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { Button, vocab } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { toolActionLabel, toolIntent } from "@/features/agent/public/messagePresentation";
import {
  resolvedWorkspaceCwd,
  useAcknowledgeEffects,
  useActiveSessionId,
  useActiveSessionWorkspace,
  useUnknownOutcomes,
} from "@/features/agent/public/session";
import { useActiveHistoryId } from "@/features/agent/public/sessionMaterial";
import { useComposer } from "@/features/composer/public/composer";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { useT } from "@/lib/i18n/index";
import { AgentTrayNotice, ToolText } from "@/ui/agent/index";
import { Icon, TextButton } from "@/ui/index";

const styles = stylex.create({
  told: { display: "flex", flexWrap: "wrap", columnGap: space.s3, minWidth: 0 },
});

/** An action that may have taken effect holds its Session until the user has checked it. */
export function UnknownOutcomesRow() {
  const t = useT();
  const sessionId = useActiveSessionId();
  const historyId = useActiveHistoryId();
  const outcomes = useUnknownOutcomes();
  const folder = resolvedWorkspaceCwd(useActiveSessionWorkspace());
  const composer = useComposer();
  const acknowledge = useAcknowledgeEffects();
  const openSource = useOpenReferenceSource();
  const [pending, setPending] = useState(false);

  const goOn = async () => {
    if (!historyId) return;
    setPending(true);
    const effectIds = outcomes.map(({ effect }) => effect.id);
    if (await acknowledge({ sessionId, historyId, effectIds })) composer.focus();
    setPending(false);
  };

  return (
    <AgentTrayNotice
      shown={outcomes.length > 0 && historyId !== null}
      mark={
        <Icon
          name="alert"
          size="sm"
          className={stylex.props(vocab.hold, vocab.warning).className}
        />
      }
      action={
        <Button size="sm" variant="ghost" isPending={pending} onClick={() => void goOn()}>
          {t("unknownOutcomes.action.continue")}
        </Button>
      }
    >
      <span {...stylex.props(styles.told)}>
        <span>{t("unknownOutcomes.title", { count: outcomes.length })}</span>
        {outcomes.map(({ effect, call, childRunId }) => {
          const { tool: source, title, target } = effect;
          const { label, detail } = call
            ? toolIntent(t, call, folder)
            : {
                label: toolActionLabel(t, { name: source.name, title, source }, "action"),
                detail: target && { kind: "machine" as const, value: target },
              };
          return (
            <TextButton
              key={effect.id}
              size="xs"
              className={stylex.props(vocab.min).className}
              onClick={({ currentTarget }) =>
                void openSource(
                  { kind: "tool", sessionId, itemId: effect.id, childRunId },
                  currentTarget,
                )
              }
            >
              <ToolText value={label} />
              {detail && <ToolText value={detail} />}
            </TextButton>
          );
        })}
      </span>
    </AgentTrayNotice>
  );
}
