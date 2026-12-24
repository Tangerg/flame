import { choiceKey } from "../application/sourceKey";
import { useContext } from "react";
import type { GoalEditorInput } from "@flame/component-sdk";
import { GoalEditorTarget } from "@/features/goal/public/editorTarget";
import { useGoalCommands } from "@/features/goal/public/goals";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

export function InstalledGoalEditor(props: InstalledComponentProps) {
  const target = useContext(GoalEditorTarget);
  const { update } = useGoalCommands();
  const author = target?.goal.author;
  const binding = props.binding;
  if (!target || !author || !binding || choiceKey(author) !== choiceKey(binding)) return null;

  const { goalId, version, historyId, objective, sessionId } = target.goal;
  const input: GoalEditorInput = {
    goalId,
    version,
    objective,
    disabled: target.disabled,
    registerOpen: target.registerOpen,
    save(next) {
      props.resources.throwIfAborted();
      return update({ sessionId, historyId, goalId, version, objective: next });
    },
  };
  return (
    <RenderingComponent {...props} sessionId={sessionId} historyId={historyId} input={input} />
  );
}
