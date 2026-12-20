import type { z } from "zod";
import {
  DesktopFailureSchema,
  type DesktopHostMethods,
  DesktopMethods,
} from "@/platform/desktop.generated";

type DesktopFailure = z.infer<typeof DesktopFailureSchema>;

export class DesktopError extends Error implements DesktopFailure {
  constructor(
    readonly code: DesktopFailure["code"],
    message: string,
    options?: ErrorOptions,
  ) {
    super(message, options);
    this.name = "DesktopError";
  }
}

export async function callDesktop<M extends keyof DesktopHostMethods>(
  binding: { call(method: string, ...args: unknown[]): Promise<unknown> },
  method: M,
  ...args: DesktopHostMethods[M]["args"]
): Promise<DesktopHostMethods[M]["result"]> {
  const contract = DesktopMethods[method];
  const checked = contract.args.safeParse(args);
  if (!checked.success) {
    throw new DesktopError("invalid_args", `invalid arguments for ${method}`, {
      cause: checked.error,
    });
  }
  let value: unknown;
  try {
    value = await binding.call(contract.name, ...checked.data);
  } catch (cause) {
    const failure = DesktopFailureSchema.safeParse(
      cause instanceof Error ? cause.cause : undefined,
    );
    if (failure.success) throw new DesktopError(failure.data.code, failure.data.message, { cause });
    throw new DesktopError(
      cause instanceof ReferenceError ? "host_unavailable" : "host_failed",
      `desktop host call failed for ${method}`,
      { cause },
    );
  }
  const reply = contract.result.safeParse(value);
  if (!reply.success)
    throw new DesktopError("host_failed", `invalid response for ${method}`, { cause: reply.error });
  return reply.data;
}
