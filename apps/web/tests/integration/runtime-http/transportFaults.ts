import {
  mutationSettlementIsUnknown,
  type FlameClient,
  type MutationPromise,
} from "@flame/runtime-client";
import { expect } from "vitest";

type UnaryCutpoint = "beforeCommit" | "afterCommit";

export function replayAfterCommitLoss(
  connect: (fetch: typeof globalThis.fetch, name: string) => FlameClient,
  name: string,
) {
  return async <T>(method: string, call: (client: FlameClient) => MutationPromise<T>): Promise<T> => {
    const fault = faultUnaryResponse(method, "afterCommit");
    const client = connect(fault.fetch, name);
    try {
      const original = call(client);
      await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(fault.attempts()).toBe(1);
      const retried = original.retry();
      expect(retried.idempotencyKey).toBe(original.idempotencyKey);
      const value = await retried;
      expect(fault.attempts()).toBe(2);
      return value;
    } finally {
      await client.close();
    }
  };
}

function requestMethod(init?: RequestInit): string | undefined {
  if (typeof init?.body !== "string") return undefined;
  return (JSON.parse(init.body) as { method?: string }).method;
}

function lostResponse(response: Response, detail: string): Response {
  const body = new ReadableStream<Uint8Array>({
    pull(controller) {
      controller.error(new Error(detail));
    },
  });
  return new Response(body, {
    headers: response.headers,
    status: response.status,
    statusText: response.statusText,
  });
}

export function faultUnaryResponse(
  method: string,
  cutpoint: UnaryCutpoint,
): { attempts: () => number; fetch: typeof fetch } {
  let attempts = 0;
  let injected = false;
  const faultFetch: typeof fetch = async (input, init) => {
    if (requestMethod(init) !== method) return globalThis.fetch(input, init);
    attempts += 1;
    if (injected) return globalThis.fetch(input, init);
    injected = true;
    if (cutpoint === "beforeCommit") {
      throw new Error("injected disconnect before Runtime admission");
    }

    const committed = await globalThis.fetch(input, init);
    await committed.arrayBuffer();
    return lostResponse(committed, "injected response body loss after Runtime commit");
  };
  return { attempts: () => attempts, fetch: faultFetch };
}

export function faultStreamOpening(method: string): {
  attempts: () => number;
  fetch: typeof fetch;
} {
  let attempts = 0;
  let injected = false;
  const faultFetch: typeof fetch = async (input, init) => {
    if (requestMethod(init) !== method) return globalThis.fetch(input, init);
    attempts += 1;
    const committed = await globalThis.fetch(input, init);
    if (injected) return committed;
    injected = true;
    if (!(committed.headers.get("Content-Type") ?? "").includes("text/event-stream")) {
      throw new Error(`expected ${method} to return an event stream`);
    }
    await committed.body?.cancel("injected opening response loss after Runtime commit");
    return lostResponse(committed, "injected opening response loss after Runtime commit");
  };
  return { attempts: () => attempts, fetch: faultFetch };
}
