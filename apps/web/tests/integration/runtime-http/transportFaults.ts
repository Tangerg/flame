import {
  mutationSettlementIsUnknown,
  type FlameClient,
  type MutationPromise,
} from "@flame/runtime-client";
import { expect } from "vitest";

/** Transform complete frames only. A transport chunk can end inside a UTF-8 code point. */
export function transformSSE(
  response: Response,
  change: (frame: string) => string | Promise<string>,
) {
  if (!response.body) throw new Error("missing event stream");
  let buffered = "";
  const frames = new TransformStream<string, string>({
    async transform(chunk, controller) {
      buffered += chunk;
      for (let end; (end = buffered.indexOf("\n\n")) >= 0;) {
        const frame = buffered.slice(0, end + 2);
        buffered = buffered.slice(end + 2);
        const result = await change(frame);
        if (result) controller.enqueue(result);
      }
    },
    flush(controller) {
      if (buffered) controller.enqueue(buffered);
    },
  });
  return new Response(
    response.body
      .pipeThrough(new TextDecoderStream())
      .pipeThrough(frames)
      .pipeThrough(new TextEncoderStream()),
    response,
  );
}

type UnaryCutpoint = "beforeCommit" | "afterCommit";

export function replayAfterCommitLoss(connect: (fetch: typeof globalThis.fetch) => FlameClient) {
  return async <T>(
    method: string,
    call: (client: FlameClient) => MutationPromise<T>,
  ): Promise<T> => {
    const fault = faultUnaryResponse(method, "afterCommit");
    const client = connect(fault.fetch);
    try {
      const original = call(client);
      await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(fault.attempts()).toBe(1);
      const retried = original.retry();
      expect(retried.idempotencyKey).toBe(original.idempotencyKey);
      const value = await retried;
      expect(fault.lookups()).toEqual([original.idempotencyKey]);
      expect(fault.attempts()).toBe(1);
      return value;
    } finally {
      await client.close();
    }
  };
}

export function lookupKey(init?: RequestInit): string | undefined {
  if (requestMethod(init) !== "commands.get") return undefined;
  return (JSON.parse(String(init?.body)) as { params: { key: string } }).params.key;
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
): { attempts: () => number; lookups: () => readonly string[]; fetch: typeof fetch } {
  const lookedUp: string[] = [];
  let attempts = 0;
  let injected = false;
  const faultFetch: typeof fetch = async (input, init) => {
    const inspected = lookupKey(init);
    if (inspected) lookedUp.push(inspected);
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
  return { attempts: () => attempts, lookups: () => lookedUp, fetch: faultFetch };
}
