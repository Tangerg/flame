import {
  type AgentSessionStatePort,
  type AgentSessionViewPort,
} from "@/features/agent/application/session/sessionAccess";
import { type AgentRuntimeGateway } from "@/features/agent/application/runtimeGateway";
import { type AgentCommands } from "@/features/agent/application/agentCommandOwner";
import { type createAgentSessionUsage } from "@/features/agent/application/session/sessionUsage";
import { type AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { type AnswerDrafts } from "@/features/agent/application/hitl/answerDrafts";
import { type ApprovalActionRegistry } from "@/features/agent/application/hitl/approvalActions";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
export interface AgentDependencies {
  readonly notifications: NotificationFeed;
  readonly state: AgentSessionStatePort;
  readonly view: AgentSessionViewPort;
  useObserveActiveSession(): void;
  readonly runtime: AgentRuntimeGateway;
  readonly commands: AgentCommands;
  readonly usage: ReturnType<typeof createAgentSessionUsage>;
  readonly sharedMaterial: AgentSharedMaterial;
  readonly answers: AnswerDrafts;
  readonly approvalActions: ApprovalActionRegistry;
}
