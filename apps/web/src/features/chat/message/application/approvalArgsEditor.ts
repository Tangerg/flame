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
function editedArgs(
  args: Record<string, unknown>,
  draft: Draft,
  editableFields: readonly string[],
) {
  if ((draft.kind === "command" || draft.kind === "patch") && !draft.text.trim()) return null;
  let changed;
  if (draft.kind === "json") {
    const edited = parseArgs(draft.text);
    if (!edited) return null;
    const fixed = { ...args };
    for (const field of editableFields) {
      delete fixed[field];
    }
    changed = { ...fixed, ...edited };
  } else {
    changed = { ...args, [draft.kind]: draft.text };
  }
  return equalJSON(args, changed) ? undefined : changed;
}

export function useApprovalArgsEditor(
  { proposal, editableFields }: ApprovalRequest["options"],
  clearFailure?: () => void,
) {
  const [draft, setDraft] = useState<Draft>();
  const [invalid, setInvalid] = useState(false);
  const args = proposal.arguments;
  const editable = editableFields.length > 0 && isJSONObject(args);
  const field = primaryField(proposal);
  const direct: Draft | undefined =
    field && editable && editableFields.includes(field) && typeof args[field] === "string"
      ? { kind: field, text: args[field] }
      : undefined;

  function change(next?: Draft) {
    clearFailure?.();
    setInvalid(false);
    setDraft(next);
  }

  function editAll() {
    if (!editable) return;
    const fields = Object.fromEntries(editableFields.map((name) => [name, args[name]]));
    if (draft && draft.kind !== "json") fields[draft.kind] = draft.text;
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
    const value = editedArgs(args, draft, editableFields);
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
    editAll: draft && draft.kind !== "json" && editableFields.length > 1 ? editAll : undefined,
    cancel: () => change(),
    setText: (text: string) => {
      if (draft) change({ ...draft, text });
    },
    commit,
  };
}
