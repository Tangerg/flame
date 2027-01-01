import { useState } from "react";
import { equalJSON, isJSONObject, parseJSON, prettyJSON } from "@frame/sdk/json";
import type { ApprovalRequest } from "@/features/agent/public/hitl";

type ApprovalEditField = "command" | "patch" | "new_string" | "json";
type Draft = { kind: ApprovalEditField; text: string };

function primaryField({ tool }: ApprovalRequest["options"]["proposal"]) {
  if (tool.origin !== "builtin") return undefined;
  switch (tool.name) {
    case "shell":
      return "command";
    case "edit":
      return "new_string";
    case "apply_patch":
      return "patch";
    default:
      return undefined;
  }
}

function parseArgs(text: string) {
  try {
    const parsed = parseJSON(text);
    return isJSONObject(parsed) ? parsed : null;
  } catch (error) {
    if (error instanceof SyntaxError) return null;
    throw error;
  }
}

/** Null while what was typed cannot be sent, undefined when it changes nothing. */
function editedArgs(args: Record<string, unknown>, draft: Draft, fixedPath: string | undefined) {
  if ((draft.kind === "command" || draft.kind === "patch") && !draft.text.trim()) return null;
  const changed =
    draft.kind === "json" ? parseArgs(draft.text) : { ...args, [draft.kind]: draft.text };
  if (changed && fixedPath !== undefined && !("path" in changed)) changed.path = fixedPath;
  return equalJSON(args, changed) ? undefined : changed;
}

export function useApprovalArgsEditor(
  { proposal, editablePaths }: ApprovalRequest["options"],
  clearFailure?: () => void,
) {
  const [draft, setDraft] = useState<Draft>();
  const [invalid, setInvalid] = useState(false);
  const args = proposal.arguments;
  const editable = editablePaths.length > 0 && isJSONObject(args);
  const field = primaryField(proposal);
  const direct: Draft | undefined =
    field && editable && editablePaths.includes(`/${field}`) && typeof args[field] === "string"
      ? { kind: field, text: args[field] }
      : undefined;
  const fixedPath =
    editable &&
    proposal.tool.origin === "builtin" &&
    (proposal.tool.name === "edit" || proposal.tool.name === "read") &&
    typeof args.path === "string" &&
    !editablePaths.includes("/path")
      ? args.path
      : undefined;

  function change(next?: Draft) {
    clearFailure?.();
    setInvalid(false);
    setDraft(next);
  }

  function editAll() {
    if (!editable) return;
    const fields = { ...args };
    if (draft && draft.kind !== "json") fields[draft.kind] = draft.text;
    if (fixedPath !== undefined) delete fields.path;
    change({ kind: "json", text: prettyJSON(fields) });
  }

  function edit() {
    if (direct) {
      change(direct);
    } else {
      editAll();
    }
  }

  function commit() {
    if (!draft || !editable) return undefined;
    const value = editedArgs(args, draft, fixedPath);
    if (value === null) setInvalid(true);
    return value;
  }

  return {
    editable,
    draft,
    /** The arguments without the text under edit, to see what it takes the place of. */
    replaced: draft?.kind === "new_string" && editable ? { ...args, new_string: "" } : undefined,
    invalid,
    edit,
    editAll: draft && draft.kind !== "json" && editablePaths.length > 1 ? editAll : undefined,
    cancel: () => change(),
    setText: (text: string) => {
      if (draft) change({ ...draft, text });
    },
    commit,
  };
}
