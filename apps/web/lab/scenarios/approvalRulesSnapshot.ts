import { type RuleSet } from "@flame/runtime-client/wire";
import { VISUAL_WORKSPACE_ID } from "./agentFixtureFacts";

export const VISUAL_APPROVAL_RULES: RuleSet = {
  version: "visual-rules",
  items: [
    {
      id: "rule-session-status",
      scope: "session",
      scopeId: "ses_1",
      decision: "allow",
      version: "visual-1",
      createdAt: "2026-12-01T10:00:00Z",
      tool: { origin: "builtin", version: "builtin/1", fingerprint: "a".repeat(64), name: "shell" },
      subject: {
        kind: "exact",
        field: "command",
        workspaceId: VISUAL_WORKSPACE_ID,
        value: "git status",
      },
      stale: false,
    },
    {
      id: "rule-folder-edit",
      scope: "workspace",
      scopeId: VISUAL_WORKSPACE_ID,
      decision: "allow",
      version: "visual-1",
      createdAt: "2026-12-01T10:00:00Z",
      tool: { origin: "builtin", version: "builtin/1", fingerprint: "a".repeat(64), name: "edit" },
      subject: { kind: "all" },
      stale: false,
    },
    {
      id: "rule-global-force-push",
      scope: "global",
      decision: "deny",
      version: "visual-1",
      createdAt: "2026-12-01T10:00:00Z",
      tool: { origin: "builtin", version: "builtin/1", fingerprint: "a".repeat(64), name: "shell" },
      subject: {
        kind: "exact",
        field: "command",
        workspaceId: VISUAL_WORKSPACE_ID,
        value: "git push --force",
      },
      stale: false,
    },
    {
      id: "rule-global-issues",
      scope: "global",
      decision: "allow",
      version: "visual-1",
      createdAt: "2026-12-01T10:00:00Z",
      tool: {
        origin: "mcp",
        version: "mcp/1",
        fingerprint: "b".repeat(64),
        name: "list_issues",
        serverId: "user:linear",
      },
      subject: { kind: "all" },
      stale: true,
    },
  ],
};
