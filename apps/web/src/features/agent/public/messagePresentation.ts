export {
  approvalHeadline,
  toolActionLabel,
  type ToolDetail,
} from "@/features/agent/presentation/toolLabel";
export { builtinToolName } from "@/features/agent/domain/toolCategory";
export {
  planRenderUnits,
  type MessageRenderUnit,
  type ToolPlacement,
} from "@/features/agent/presentation/messageRenderUnits";
export {
  changedLines,
  type FileChange,
  recordedPath,
  requestedFileChanges,
  requestedReplacement,
  toolFileChanges,
} from "@/features/agent/presentation/fileChanges";
export {
  activityStatus,
  summarizeActivity,
  toolActivity,
} from "@/features/agent/presentation/activitySummary";
export {
  changedFiles,
  reviewFileName,
  settledApproval,
  toolIntent,
  toolMetaItems,
} from "@/features/agent/presentation/toolPresentation";
export type {
  ToolIntent,
  ToolMetaItem,
  ToolMetaTone,
} from "@/features/agent/presentation/toolPresentation";
export {
  answerExpectation,
  answerFits,
  answerWords,
  choiceWords,
  chooseAnswer,
  offeredChoices,
  questionAnswer,
  questionAnswered,
  questionDraft,
  readAnswer,
  takesOwnWords,
  writeAnswer,
} from "@/features/agent/presentation/questionPresentation";
export type { QuestionDraft } from "@/features/agent/presentation/questionPresentation";
