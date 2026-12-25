export {
  approvalHeadline,
  toolActionLabel,
  type ToolDetail,
} from "@/features/agent/presentation/toolLabel";
export { builtinToolName } from "@/features/agent/domain/toolCategory";
export {
  planRenderUnits,
  waveStepCount,
  waveToolCalls,
} from "@/features/agent/presentation/messageRenderUnits";
export type {
  MessageRenderUnit,
  ToolResultPlacement,
} from "@/features/agent/presentation/messageRenderUnits";
export {
  changedLines,
  type FileChange,
  requestedFileChanges,
  toolArguments,
} from "@/features/agent/presentation/fileChanges";
export {
  activityStatus,
  failedDelegations,
  summarizeActivity,
} from "@/features/agent/presentation/activitySummary";
export {
  changedFiles,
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
  clearQuestionAnswer,
  createQuestionDraft,
  questionAnswerText,
  questionDraftComplete,
  questionSettled,
  setQuestionOptions,
  setQuestionText,
} from "@/features/agent/presentation/questionPresentation";
export type {
  QuestionAnswers,
  QuestionDraft,
} from "@/features/agent/presentation/questionPresentation";
