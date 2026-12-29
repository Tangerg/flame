import { openBodyEnd } from "../../apps/web/src/features/chat/message/ui/markdown/markdownFences.ts";
import {
  declaresEdit,
  ExpressBlock,
} from "../../plugins/genui/contracts/express.ts";

// Call only after matching a contiguous preview to the committed text. Replay
// the original chunk boundaries without charging the parser to transport.
export function replayFence(source, fence, parts) {
  const stream = new ExpressBlock();
  let firstDeclarationMs;
  let firstEligibleMs;
  let firstEditableOpenMs;
  let firstEditableFenceMs;
  let editableChunks = 0;
  for (const { through, ms } of parts) {
    if (through < fence.body) continue;
    firstEditableOpenMs ??= ms;
    editableChunks++;
    if (through >= fence.close.end) {
      firstEditableFenceMs = ms;
      break;
    }
    if (through === fence.body) continue;
    const prefix = source.slice(0, through - fence.body);
    stream.update(
      prefix.slice(0, openBodyEnd(prefix, fence.marker)),
      false,
      (surface, _, bindings) => {
        // A provisional string is never an admitted declaration. Eligibility
        // cannot establish visibility or acceptance of a real input event.
        if (!bindings || firstEligibleMs !== undefined) return;
        if (!surface.componentsModel.has(surface.rootId)) return;
        firstDeclarationMs ??= ms;
        for (const id of bindings.ready.keys()) {
          const component = surface.componentsModel.get(id);
          if (component && declaresEdit(component)) {
            firstEligibleMs = ms;
            break;
          }
        }
      },
    );
  }
  let surface;
  stream.update(source, true, (accepted) => {
    surface = accepted;
  });
  return {
    surface,
    earlyEdit: firstEligibleMs !== undefined,
    timing: {
      firstEditableOpenMs,
      firstDeclarationMs: firstDeclarationMs ?? firstEditableFenceMs,
      firstEligibleMs,
      firstEditableFenceMs,
      editableChunks,
    },
  };
}
