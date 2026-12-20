import { stringifyJSON } from "@frame/sdk/json";
import type { RuntimeClient, CallContext } from "@flame/backend-sdk";
import type {
  PluginContribution,
  PluginInstallation,
  Page,
  Release,
  ContractDoc,
} from "@flame/runtime-client/wire";
import {
  InvalidPresentation,
  type CapturedContribution,
  type OperationRequest,
} from "../contracts/document";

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
          if (!unavailable.has(contribution.serverId))
            callables.push({ name: release.summary.name, contribution });
        }
      }
      cursor = page.next;
    } while (cursor);
    return new OperationCatalog(callables, runtime, context);
  }

  describe(contributionId?: string) {
    return this.callables.flatMap(({ name, contribution }) => {
      if (contributionId !== undefined && contribution.id !== contributionId)
        return [];
      const { source } = contribution;
      return contribution.operations
        .filter((op) => op.callable)
        .map((op) => ({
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
    const method = contribution?.operations.find(
      (op) => op.name === name && op.callable,
    );
    if (matches.length !== 1 || !contribution || !method)
      throw new InvalidPresentation(
        "operation requires one available callable method",
      );
    return { source: contribution.source, method };
  }

  async method(installationId: string, contributionId: string, name: string) {
    const { source } = this.resolve(installationId, contributionId, name);
    const doc = (await this.runtime["plugins.contract"]!(
      { source },
      { signal: this.context.signal, invocation: this.context.invocation },
    )) as ContractDoc;
    const signature = doc.signatures?.find(
      (entry) => entry.operation.name === name,
    );
    if (!signature)
      throw new InvalidPresentation("method signature unavailable inline");
    return {
      installation_id: installationId,
      contribution: contributionId,
      reference: source.contract,
      method_json: stringifyJSON(signature),
    };
  }

  capture(requests: readonly OperationRequest[]): CapturedContribution[] {
    const captured = new Map<string, CapturedContribution>();
    for (const request of requests) {
      const { source, method } = this.resolve(
        request.installationId,
        request.contribution,
        request.method,
      );
      const key = JSON.stringify([
        source.installationId,
        source.contributionId,
      ]);
      const entry = captured.get(key) ?? { source, operations: [] };
      if (entry.operations.some((op) => op.name === method.name)) continue;
      const { name, kind, target, delivery } = method;
      if (
        (kind !== "query" && kind !== "command") ||
        (delivery !== "single" && delivery !== "stream")
      )
        throw new InvalidPresentation("operation has unsupported delivery");
      entry.operations.push({ name, kind, target, delivery });
      captured.set(key, entry);
    }
    return [...captured.values()];
  }
}
