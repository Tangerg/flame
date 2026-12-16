import { service } from "dougong/contracts";
import { type AgentSessionLifecycle } from "@/features/agent/public/session";
export interface AgentSessions {
  getActiveSessionId: () => string;
  getLifecycleSnapshot: () => AgentSessionLifecycle;
  subscribeActiveSessionId: (listener: (sessionId: string) => void) => () => void;
  subscribeLifecycle: (listener: (state: AgentSessionLifecycle) => void) => () => void;
  subscribeDeleted: (listener: (sessionId: string) => void) => () => void;
}

export const AGENT_SESSIONS = service<AgentSessions>("flame.agent.sessions");
