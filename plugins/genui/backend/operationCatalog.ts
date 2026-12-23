import { randomBytes } from "node:crypto";
import { stringifyJSON } from "@frame/sdk/json";
import {
  Refusal,
  type RuntimeClient,
  type CallContext,
} from "@flame/backend-sdk";
import { INSTALLATION_SCOPE } from "@flame/runtime-client";
import type {
  PluginContribution,
  PluginInstallation,
  Page,
  Release,
  ContractDoc,
  Target,
} from "@flame/runtime-client/wire";
import { operationRecord } from "../contracts/operations";

interface Callable {
  name: string;
  contribution: PluginContribution;
}

export class OperationCatalog {
  private constructor(
    private readonly callables: Callable[],
    private readonly runtime: RuntimeClient,
    private readonly context: CallContext,
  ) {}

  static async load(
    runtime: RuntimeClient,
    context: CallContext,
    installationId?: string,
  ) {
    const options = { signal: context.signal, invocation: context.invocation };
    const callables: Callable[] = [];
    let cursor: string | undefined;
    do {
      const page = (await runtime["plugins.list"]!(
        {
          enabled: true,
          ...(installationId ? { installationId } : {}),
          ...(cursor ? { cursor } : {}),
        },
        options,
      )) as Page<PluginInstallation>;
      for (const installation of page.items) {
        if (
          installation.presentation !== "admitted" ||
          installation.realization !== "available"
        )
          continue;
        const unavailable = new Set([
          ...installation.disabledServers,
          ...installation.unavailableBackends,
        ]);
        const release = (await runtime["plugins.release"]!(
          {
            installationId: installation.id,
            release: installation.selected.digest,
          },
          options,
        )) as Release;
        for (const contribution of release.contributions) {
          if (unavailable.has(contribution.serverId)) continue;
          // Only a user action in the session component can invoke a professional method.
          const operations = contribution.operations.filter(
            (op) => op.audience === "professional",
          );
          if (operations.length)
            callables.push({
              name: release.summary.name,
              contribution: { ...contribution, operations },
            });
        }
      }
      cursor = page.next;
    } while (cursor);
    return new OperationCatalog(callables, runtime, context);
  }

  describe(contributionId?: string, query?: string) {
    const methods = this.callables.flatMap(({ name, contribution }) => {
      if (contributionId !== undefined && contribution.id !== contributionId)
        return [];
      const { source } = contribution;
      return contribution.operations.map((op) => ({
        installation_id: source.installationId,
        name,
        contribution: source.contributionId,
        reference: source.contract,
        method: op.name,
        kind: op.kind,
        target: op.target,
        streaming: op.delivery === "stream",
      }));
    });
    if (!query) return methods;
    const keyword = query.toLowerCase();
    return methods.filter(({ name, contribution, method }) =>
      [name, contribution, method].some((field) =>
        field.toLowerCase().includes(keyword),
      ),
    );
  }

  private resolve(
    installationId: string,
    contributionId: string,
    name: string,
  ) {
    const matches = this.callables.filter(
      ({ contribution }) =>
        contribution.source.installationId === installationId &&
        contribution.id === contributionId,
    );
    const contribution = matches[0]?.contribution;
    const method = contribution?.operations.find((op) => op.name === name);
    if (matches.length !== 1 || !contribution || !method)
      throw new Refusal(
        "operation_unavailable",
        "Choose one available method from the operation list.",
      );
    return { source: contribution.source, method };
  }

  async bind(
    installationId: string,
    contributionId: string,
    name: string,
    target?: Target,
  ) {
    const { source, method } = this.resolve(
      installationId,
      contributionId,
      name,
    );
    if (method.target === INSTALLATION_SCOPE) {
      if (target)
        throw new Refusal(
          "invalid_target",
          "Omit target for an installation method.",
        );
      target = { scope: INSTALLATION_SCOPE, reference: installationId };
    }
    if (!target || target.scope !== method.target)
      throw new Refusal(
        "invalid_target",
        "Provide the listed scope and the exact target reference.",
      );
    const doc = (await this.runtime["plugins.contract"]!(
      { source },
      { signal: this.context.signal, invocation: this.context.invocation },
    )) as ContractDoc;
    const signature = doc.signatures?.find(
      (entry) => entry.operation.name === name,
    );
    if (!signature)
      throw new Refusal(
        "operation_unavailable",
        "The method signature is unavailable.",
      );
    const operation = operationRecord.parse({
      id: "op_" + randomBytes(8).toString("hex"),
      binding: { source, operation: method.name, target },
      kind: method.kind,
      delivery: method.delivery,
    });
    return {
      content: {
        action: operation.id,
        // The backend's current authority says nothing about a later button click.
        method_json: stringifyJSON({ ...signature, operation: method }),
        target,
      },
      details: { operation },
    };
  }
}
