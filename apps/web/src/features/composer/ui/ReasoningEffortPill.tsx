import * as stylex from "@stylexjs/stylex";
import { useT } from "@/lib/i18n/index";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { vocab, Dropdown } from "@flame/ui";
import { AgentComposerChip } from "@/ui/agent/index";
import { corner, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useComposer } from "@/features/composer/public/composer";
import { useSelectedModelSelection } from "@/features/composer/public/selectedModel";
import { toolbarStyles } from "@/features/composer/toolbarStyles";
import { useComposerChoicePopup } from "@/features/composer/ui/composerToolbarPopup";
const styles = stylex.create({
  meter: {
    display: "inline-flex",
    height: "var(--icon-sm)",
    width: "var(--icon-sm)",
    flexShrink: 0,
    alignItems: "flex-end",
    justifyContent: "center",
    gap: "1.5px",
  },
  bar: { width: "2px", backgroundColor: "currentColor" },
  composerMeter: { height: "var(--icon-composer)", width: "var(--icon-composer)" },
  unlit: { opacity: 0.28 },
  row: { gap: space.s2 },
});

function EffortMeter({
  index,
  count,
  size = "sm",
}: {
  index: number;
  count: number;
  size?: "sm" | "composer";
}) {
  const bars = Math.max(1, count - 1);
  return (
    <span aria-hidden {...stylex.props(styles.meter, size === "composer" && styles.composerMeter)}>
      {Array.from({ length: bars }, (_, bar) => (
        <span
          key={bar}
          {...stylex.props(styles.bar, corner.pill, bar >= index && styles.unlit)}
          style={{ height: `${Math.round(((bar + 1) / bars) * 100)}%` }}
        />
      ))}
    </span>
  );
}

export function ReasoningEffortPill() {
  const t = useT();
  const selection = useSelectedModelSelection();
  const setModel = useComposer().useSetModelPreference();
  const popup = useComposerChoicePopup();
  if (!selection?.model) return null;
  const { model } = selection;
  const levels = model.reasoningLevels;
  const current = selection.reasoningEffort;
  if (current === undefined || levels.length < 2) return null;
  return (
    <Dropdown onOpenChange={popup.onOpenChange}>
      <AgentComposerChip
        ref={popup.triggerRef}
        type="button"
        actionLabel={t("composer.switchReasoningEffort")}
        variant="ghost"
        leading={
          <EffortMeter index={levels.indexOf(current)} count={levels.length} size="composer" />
        }
        label={reasoningEffortLabel(current, t)}
        labelVisibility="wide"
      />
      <Dropdown.Popover placement="bottom start" ref={popup.popupRef} finalFocus={popup.finalFocus}>
        <Dropdown.Menu>
          <div aria-hidden {...stylex.props(toolbarStyles.menuHeading, typeStep.uiSm)}>
            {t("composer.reasoningEffort")}
          </div>
          <Dropdown.Section
            selectionMode="single"
            selectedKeys={[current]}
            onSelectionChange={([next]) => {
              const effort = levels.find((effort) => effort === next);
              if (effort !== undefined) {
                popup.resumeDraftAfterChoice();
                setModel({
                  provider: model.provider,
                  model: model.id,
                  reasoningEffort: effort,
                });
              }
            }}
          >
            {levels.map((effort, index) => (
              <Dropdown.Item id={effort} key={effort}>
                <EffortMeter index={index} count={levels.length} />
                <span {...stylex.props(vocab.fill, vocab.truncate, typeStep.uiMd)}>
                  {reasoningEffortLabel(effort, t)}
                </span>
                <Dropdown.ItemIndicator />
              </Dropdown.Item>
            ))}
          </Dropdown.Section>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
