import type { Request } from "@flame/runtime-client/wire";
import { useAnswer } from "@/features/agent/public/hitl";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";

/** Once answered it stays so until it has left the screen. */
export function useRequestAnswer(request: Request) {
  const { state, submit } = useAnswer(request);
  return {
    isPending: state !== "unsubmitted",
    isSettled: state === "settled",
    disabled: !useRuntimeCommandsAvailable(),
    submit,
  };
}
