import { useContext } from "react";
import type { GoalEditorInput } from "@flame/component-sdk";
import { GoalEditorTarget } from "@/features/goal/public/editorTarget";
import { useGoalCommands } from "@/features/goal/public/goals";
import { useT } from "@/lib/i18n/index";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

export function InstalledGoalEditor(props: InstalledComponentProps) {
  const target = useContext(GoalEditorTarget);
  const { update } = useGoalCommands();
  const t = useT();
  const author = target?.goal.author;
  const binding = props.binding;
  if (
    !target ||
    !author ||
    !binding ||
    author.installationId !== binding.installationId ||
    author.release !== binding.digest ||
    author.contribution !== binding.contribution
  )
    return null;

  const { incarnationId, objective, sessionId } = target.goal;
  const input: GoalEditorInput = {
    incarnationId,
    objective,
    disabled: target.disabled,
    closeLabel: t("common.close"),
    cancelLabel: t("common.cancel"),
    registerOpen: target.registerOpen,
    save(next) {
      props.resources.throwIfAborted();
      return update({ sessionId, incarnationId, objective: next });
    },
  };
  return <RenderingComponent {...props} sessionId={sessionId} input={input} />;
}
