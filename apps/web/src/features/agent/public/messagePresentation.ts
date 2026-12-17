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
  approvalDecisionLabel,
  recordedChangedPaths,
  summarizeActivity,
  toolActivityStatus,
  toolGroupNeedsAttention,
  toolIntent,
  toolMetaItems,
} from "@/features/agent/presentation/toolPresentation";
export type {
  ToolActivityCounts,
  ToolIntent,
  ToolMetaItem,
  ToolMetaTone,
} from "@/features/agent/presentation/toolPresentation";
export {
  clearQuestionAnswer,
  createQuestionDraft,
  questionAnswerText,
  questionDraftAnswers,
  questionDraftComplete,
  questionSettled,
  setQuestionOptions,
  setQuestionText,
} from "@/features/agent/presentation/questionPresentation";
export type {
  QuestionAnswers,
  QuestionDraft,
} from "@/features/agent/presentation/questionPresentation";
