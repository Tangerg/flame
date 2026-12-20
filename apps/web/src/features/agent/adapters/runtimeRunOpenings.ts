import {
  createMutationSettler,
  type FlameClient,
  type Started,
  type StartRunRequest,
  type RespondRunRequest,
} from "@flame/runtime-client";
import type { AgentRunStartOptions } from "@/features/agent/public/runOptions";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { stageInput } from "./runtimeContent";

export interface RunStartRecovery {
  readonly idempotencyKey: string;
  retry(): Promise<Started>;
}

export class RuntimeRunOpenings {
  constructor(private readonly runtimeClient: () => FlameClient) {}
  readonly #settler = createMutationSettler();

  async start(
    target: StartRunRequest["target"],
    draft: DraftPart[],
    options: AgentRunStartOptions,
    onCommand: (original: RunStartRecovery) => void,
  ) {
    const client = this.runtimeClient();
    const { provider, model, reasoningEffort } = options;
    const input = await stageInput(client, draft);
    if (this.runtimeClient() !== client)
      throw new Error("the Runtime was replaced while preparing the draft");
    return this.#settler.settle(
      (signal) =>
        client.runs.start(
          {
            target,
            input,
            ...(provider && model
              ? {
                  options: {
                    model: { provider, model, ...(reasoningEffort ? { reasoningEffort } : {}) },
                  },
                }
              : {}),
          },
          signal,
        ),
      {
        onCommand: (command) =>
          onCommand({
            idempotencyKey: command.idempotencyKey,
            retry: () => this.#settler.settle((signal) => command.retry({ signal })),
          }),
      },
    );
  }

  async respond(request: RespondRunRequest) {
    const client = this.runtimeClient();
    const response = await this.#settler.settle((signal) => client.runs.respond(request, signal));
    return { runId: response.rootRunId };
  }

  dispose() {
    this.#settler.dispose();
  }
}
