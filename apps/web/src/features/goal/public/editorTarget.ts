import { createContext } from "react";
import type { GoalEditorInput } from "@flame/component-sdk";
import type { GoalReadModel } from "@/features/goal/application/goalReadModel";

export const GoalEditorTarget = createContext<{
  readonly goal: GoalReadModel;
  readonly disabled: boolean;
  readonly registerOpen: GoalEditorInput["registerOpen"];
} | null>(null);
