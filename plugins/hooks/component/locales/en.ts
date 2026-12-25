export const en: Record<string, string> = {
  "event.PreToolUse": "Before a tool runs",
  "event.PreToolUse.matched": "Before “{{tool}}” runs",
  "event.PostToolUse": "After a tool runs",
  "event.PostToolUse.matched": "After “{{tool}}” runs",
  "event.UserPromptSubmit": "When a message is sent",
  "event.SessionStart": "When a session starts",
  "event.PreCompact": "Before the context is compacted",
  "event.Stop": "When a run ends",
  "event.Notification": "When a run waits for you",
  inject: "Added to the context",
  required: "Blocks if it fails",
  "scope.global": "Every folder",
  "scope.repository": "This repository",
  trust: "Trust this repository’s hooks",
  "trust.sub":
    "They run commands on your machine, so read them first. Trust ends as soon as one of the files changes.",
  "trust.changed":
    "The hooks changed a moment ago. Read them again, then decide.",
  empty: "No hooks yet",
  "empty.sub":
    "A hook runs your own command at a set moment, or adds text to the context. Write hooks in ~/.flame/hooks.json for every folder, or in .flame/hooks.json inside a repository, for example:",
  example: "Example of a hooks file",
  "read.failed": "Couldn’t read the hooks.",
};
