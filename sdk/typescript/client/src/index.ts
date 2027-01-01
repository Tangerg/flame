export { getWorkspace, readTaskCatalog, type TaskListing } from "./workspaces";

export { readDiff } from "./diff";
export { decodeToolResult, matchesPluginTool, readItemBody, readToolResult } from "./itemBody";

export { compareRuntimeInstants } from "./instant";
export { readConfiguredModelCatalog, type ModelCatalog } from "./modelCatalog";
export {
  isErrorType,
  OperationFailure,
  RpcConnectionError,
  RpcError,
  RpcStreamError,
  RpcProtocolError,
  RpcTransportError,
  RpcCancellationError,
  runtimeFailure,
} from "./errors";
export { asItemId, asRunId, asSessionId } from "./ids";
export type { ItemId, RunId, SessionId } from "./ids";
export type { MutationAttemptOptions, MutationPromise } from "./mutation";
export { MutationLookupError } from "./mutation";
export type {
  MutationJournalStorage,
  PluginCommandChange,
  PluginRecoveryResolution,
} from "./mutationJournal";
export {
  MutationJournalCleanupError,
  MutationJournalError,
  MutationJournalOwnershipError,
  type MutationConfirmation,
} from "./mutationJournalErrors";
export type { PendingRuntimeCommand, RuntimeCommandMethod } from "./mutationJournalEntry";
export type { PluginCommand, PluginCommandRecovery } from "./pluginCommand";
export type { PluginCommandInput, PluginCommandBinding } from "./mutationJournal";
export { createMutationSettler } from "./mutationSettlement";
export type { MutationSettler } from "./mutationSettlement";
export type { Methods } from "./methods";
export type { PendingComponentCommand } from "./componentJournal";
export type { StreamingResult } from "./stream";
export { applySessionChange, latestSessionOutcome, withEarlierHistory } from "./sessionView";
export { RunHistoryRemovedError, type RunAdmission } from "./runAdmission";
export { openingKeyDigest, type RunCommandRecovery } from "./runCommands";
export { createFlameClient, connectComponentClient } from "./sdk";
export { reconnectPause } from "./componentTransport";
export type { FlameClient, FlameClientOptions, ComponentClient } from "./sdk";
export { componentRuntime, fileComponentRuntime } from "./componentRuntime";
export type {
  ComponentAccess,
  WorkbenchRuntime,
  SessionRuntime,
  ToolResultRuntime,
  WorkspaceRuntime,
  FileComponentRuntime,
  FileSource,
} from "./componentRuntime";
export { HTTP_ENDPOINTS, PROTOCOL_VERSION } from "@flame/runtime-client/wire";
export type {
  ServerCapabilities,
  DiscoverResponse,
  Source,
  Ref,
  Receipt,
  CommandIn,
  CommandDecision,
  FailureData,
  PluginFailure,
  PluginComposition,
  CommandLookup,
  CommandBody,
  GetCommandRequest,
  RetireCommandRequest,
  Retirement,
  Content,
  ContentDecision,
  Preferences,
  SetFavoriteRequest,
  AcknowledgeEffectsRequest,
  AcknowledgedEffects,
  InputRecord,
  Delivery,
  GetInputRequest,
  GetItemRequest,
  ItemPage,
  Project,
  Session,
  Shell,
  ShellData,
  ShellStart,
  ShellExit,
  ShellState,
  ShellKey,
  ListShellsRequest,
  WatchShellRequest,
  ReleaseShellRequest,
  SessionCard,
  SessionInfo,
  DeleteSessionRequest,
  Removed,
  Workspace,
  Locator,
  Root,
  ListWorkspacesRequest,
  TaskTree,
  TreeCatalog,
  TaskKey,
  ListTasksRequest,
  Handoff,
  Confirmation,
  Archive,
  ArchiveInvocation,
  ArchiveOffload,
  ArchiveItem,
  ArchiveRun,
  Trajectory,
  Exported,
  ExportFormat,
  ExportHistoryRequest,
  Restored,
  PreviewRestoreRequest,
  RestorePreview,
  SessionView,
  WatchSessionRequest,
  ViewChange,
  SessionReset,
  PreviewDelta,
  PreviewEnd,
  ListTrajectoryRequest,
  Trace,
  ModelCall,
  ModelCallState,
  Annotation,
  FeedbackRequest,
  Actor,
  Span,
  ReviewLocation,
  Outcome,
  Effect,
  Started,
  Responded,
  StartRunRequest,
  RespondRunRequest,
  SteerRunRequest,
  Answer,
  Resolution,
  ResolvedRequest,
  Request,
  ApprovalPreview,
  PreviewRequest,
  RequestOptions,
  Field,
  Choice,
  Value,
  Block,
  ItemBody,
  ItemKind,
  ResultRecord,
  ResultOrigin,
  ResultOrigins,
  ResultOriginsRequest,
  ListItemsRequest,
  ListResultsRequest,
  CancelRunRequest,
  Cancellation,
  SessionKey,
  GetRunRequest,
  Run,
  RunActions,
  Action,
  RunDetail,
  TokenUsage,
  UsageSummary,
  HistoryProposal,
  HistoryPreview,
  Forked,
  RollbackResult,
  RollbackScope,
  RestoredDraft,
  Maintenance,
  RunOptions,
  RunSettings,
  Item,
  InputBlock,
  Plan,
  Goal,
  GoalTarget,
  FileEntry,
  Files,
  Search,
  Match,
  FilePaths,
  FileRead,
  FileFocus,
  ListFilePathsRequest,
  ListFilesRequest,
  ReadFileRequest,
  SearchFilesRequest,
  FileKind,
  SearchField,
  ReadMode,
  FileChange,
  Changes,
  ComparisonMode,
  Comparison,
  Diff,
  DiffFile,
  DiffRow,
  Checkout,
  PlanStep,
  Provider,
  SecretEdit,
  Rule,
  RuleScope,
  RuleSpec,
  RuleTarget,
  MatchSubject,
  ToolID,
  ToolSwitch,
  PutRuleRequest,
  ListRulesRequest,
  Executable,
  WriteRef,
  PageQuery,
  SecretState,
  ListMCPServersRequest,
  MCPConnection,
  MCPConnectionWrite,
  MCPServer,
  MCPStatus,
  MCPServerDraft,
  MCPServerTarget,
  MCPServerState,
  MCPTransport,
  UpdateMCPServerRequest,
  TestMCPServerRequest,
  MCPAuthorization,
  MCPAuthorizationState,
  MCPAuthorizationRequest,
  MCPAuthDetail,
  TopicName,
  Topic,
} from "@flame/runtime-client/wire";
export type { WireFeature } from "@flame/runtime-client/methods";
export { createSidecarClient } from "./sidecar";
export type { LivenessStatus, ReadinessStatus, RuntimeInfo, SidecarClient } from "./sidecar";
export { contentDigest } from "./request";
export { createHttpTransport } from "./transports/http";
export { createStreamSocket } from "./transports/streamSocket";
export { JSONRPC_VERSION } from "./rpcMessage";
export { endpointAcceptsBearer, isLoopbackEndpoint, normalizeRuntimeEndpoint } from "./endpoint";

export { errorMessage } from "./errors";
export { checkRequest, pluginContract, pluginMethod, INSTALLATION_SCOPE } from "./request";
export { RUNTIME_WATCH_METHOD } from "./transport";
export type {
  Transport,
  ContentUpload,
  PreparedUpload,
  TransportRequest,
  TransportEvent,
  TransportMessageMetadata,
  TransportSendOptions,
  TransportResponseMetadata,
} from "./transport";
export type { HttpTransportConfig } from "./transports/http";
export type { BrowserUse } from "./transports/httpConnection";
export type { StreamSocket } from "./transports/streamSocket";

export { mutationSettlementIsUnknown } from "./mutation";

export type { ShellEvent, SessionEvent, CatalogEvent } from "@flame/runtime-client/wire";
