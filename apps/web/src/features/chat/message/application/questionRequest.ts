import type { Request } from "@flame/runtime-client/wire";
import { useAnswer } from "@/features/agent/public/hitl";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";

/** Its controls keep the focus while an answer is on its way, and lose it without a Runtime. */
export function useRequestAnswer(request: Request) {
  const { state, available, submit } = useAnswer(request);
  const disabled = !useRuntimeCommandsAvailable();
  return { pending: state === "pending", disabled, readOnly: !available, submit };
}
