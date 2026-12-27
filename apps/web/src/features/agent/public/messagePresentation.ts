export {
  approvalHeadline,
  toolActionLabel,
  type ToolDetail,
} from "@/features/agent/presentation/toolLabel";
export { builtinToolName } from "@/features/agent/domain/toolCategory";
export { planRenderUnits, waveToolCalls } from "@/features/agent/presentation/messageRenderUnits";
export type {
  MessageRenderUnit,
  ToolResultPlacement,
} from "@/features/agent/presentation/messageRenderUnits";
export {
  changedLines,
  type FileChange,
  toolFileChanges,
  toolArguments,
} from "@/features/agent/presentation/fileChanges";
export {
  activityStatus,
  failedDelegations,
  summarizeActivity,
} from "@/features/agent/presentation/activitySummary";
export {
  changedFiles,
  reviewFileName,
  settledApproval,
  toolGroupNeedsAttention,
  toolIntent,
  toolMetaItems,
} from "@/features/agent/presentation/toolPresentation";
export type {
  ToolIntent,
  ToolMetaItem,
  ToolMetaTone,
} from "@/features/agent/presentation/toolPresentation";
export {
  answerWords,
  choiceWords,
  chooseAnswer,
  emptyQuestionDraft,
  questionAnswer,
  questionAnswered,
  writeAnswer,
} from "@/features/agent/presentation/questionPresentation";
export type { QuestionDraft } from "@/features/agent/presentation/questionPresentation";
